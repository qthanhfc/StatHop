package main

import (
	"net/http"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"syncvoice/internal/receiver"
)

type remoteMedia struct {
	mu           sync.RWMutex
	source       string
	device       string
	coverEnabled bool
	system       map[receiver.MediaAction]bool
	shutdownAt   time.Time
	planned      *plannedShutdown // while it waits for scripts
	microphones  microphoneSwitch
	// shutdownChanged runs outside mu when a shutdown is requested or cancelled,
	// and when a script that it waits for ends.
	shutdownChanged func()
}

func (m *remoteMedia) setSystem(settings map[receiver.MediaAction]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.system = make(map[receiver.MediaAction]bool, len(settings))
	for action, enabled := range settings {
		m.system[action] = enabled
	}
}

func (m *remoteMedia) systemAllowed(action receiver.MediaAction) bool {
	if action == receiver.MediaSystemCancelShutdown {
		return m.shutdownIn() > 0 || m.shutdownWait() != nil
	}
	if action == receiver.MediaSystemShutdownLater {
		action = receiver.MediaSystemShutdown
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if action == receiver.MediaSystemMute || action == receiver.MediaSystemMic {
		value, exists := m.system[action]
		return !exists || value
	}
	return m.system[action]
}

type mediaChoice struct{ ID, Name string }

var (
	mediaPropClear        = windows.NewLazySystemDLL("ole32.dll").NewProc("PropVariantClear")
	mediaStreamOverRandom = windows.NewLazySystemDLL("shcore.dll").NewProc("CreateStreamOverRandomAccessStream")
	mediaIStream          = windows.GUID{Data1: 0x0000000c, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

func windowsAudioDevices() []mediaChoice {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if win.FAILED(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) {
		return nil
	}
	defer win.CoUninitialize()
	var enumerator unsafe.Pointer
	if win.FAILED(win.CoCreateInstance(&clsidMMDeviceEnumerator, nil, win.CLSCTX_INPROC_SERVER, &iidMMDeviceEnumerator, &enumerator)) || enumerator == nil {
		return nil
	}
	defer releaseCOM(enumerator)
	var list unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comMethod(enumerator, 3), uintptr(enumerator), eRender, 1, uintptr(unsafe.Pointer(&list)))
	if int32(hr) < 0 || list == nil {
		return nil
	}
	defer releaseCOM(list)
	var count uint32
	hr, _, _ = syscall.SyscallN(comMethod(list, 3), uintptr(list), uintptr(unsafe.Pointer(&count)))
	if int32(hr) < 0 {
		return nil
	}
	key := struct {
		Format windows.GUID
		ID     uint32
	}{windows.GUID{Data1: 0xa45c254e, Data2: 0xdf1c, Data3: 0x4efd, Data4: [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}}, 14}
	var choices []mediaChoice
	for i := uint32(0); i < count && i < 256; i++ {
		var device unsafe.Pointer
		hr, _, _ = syscall.SyscallN(comMethod(list, 4), uintptr(list), uintptr(i), uintptr(unsafe.Pointer(&device)))
		if int32(hr) < 0 || device == nil {
			continue
		}
		var id *uint16
		hr, _, _ = syscall.SyscallN(comMethod(device, 5), uintptr(device), uintptr(unsafe.Pointer(&id)))
		if int32(hr) < 0 || id == nil {
			releaseCOM(device)
			continue
		}
		deviceID := windows.UTF16PtrToString(id)
		windows.CoTaskMemFree(unsafe.Pointer(id))
		name := deviceID
		var props unsafe.Pointer
		hr, _, _ = syscall.SyscallN(comMethod(device, 4), uintptr(device), 0, uintptr(unsafe.Pointer(&props)))
		if int32(hr) >= 0 && props != nil {
			var value struct {
				Type     uint16
				Reserved [3]uint16
				Data     uintptr
				Extra    uintptr
			}
			hr, _, _ = syscall.SyscallN(comMethod(props, 5), uintptr(props), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))
			if int32(hr) >= 0 && value.Type == 31 && value.Data != 0 {
				name = windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&value.Data)))
			}
			mediaPropClear.Call(uintptr(unsafe.Pointer(&value)))
			releaseCOM(props)
		}
		releaseCOM(device)
		choices = append(choices, mediaChoice{ID: deviceID, Name: name})
	}
	return choices
}

func (m *remoteMedia) selected() (string, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.source, m.device
}

func (m *remoteMedia) configure(source, device string, coverEnabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.source, m.device, m.coverEnabled = source, device, coverEnabled
}

func withMediaManager(fn func(unsafe.Pointer)) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := mediaRoInitialize.Call(1)
	if int32(hr) < 0 {
		return false
	}
	defer mediaRoUninitialize.Call()
	manager := mediaManager()
	if manager == nil {
		return false
	}
	defer releaseCOM(manager)
	fn(manager)
	return true
}

func windowsMediaSources() []mediaChoice {
	var choices []mediaChoice
	withMediaManager(func(manager unsafe.Pointer) {
		list := mediaGetObject(manager, 7)
		if list == nil {
			return
		}
		defer releaseCOM(list)
		var count uint32
		hr, _, _ := syscall.SyscallN(comMethod(list, 7), uintptr(list), uintptr(unsafe.Pointer(&count)))
		if int32(hr) < 0 {
			return
		}
		seen := make(map[string]bool)
		for i := uint32(0); i < count && i < 256; i++ {
			var item unsafe.Pointer
			hr, _, _ = syscall.SyscallN(comMethod(list, 6), uintptr(list), uintptr(i), uintptr(unsafe.Pointer(&item)))
			if int32(hr) < 0 || item == nil {
				continue
			}
			id := mediaString(item, 6)
			releaseCOM(item)
			if id != "" && !seen[id] {
				choices = append(choices, mediaChoice{ID: id, Name: id})
				seen[id] = true
			}
		}
	})
	return choices
}

func waitMediaBool(operation unsafe.Pointer, deadline time.Time) bool {
	if operation == nil {
		return false
	}
	defer releaseCOM(operation)
	var info unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comMethod(operation, 0), uintptr(operation), uintptr(unsafe.Pointer(&mediaAsyncInfo)), uintptr(unsafe.Pointer(&info)))
	if int32(hr) < 0 || info == nil {
		return false
	}
	defer releaseCOM(info)
	for time.Now().Before(deadline) {
		var state int32
		hr, _, _ = syscall.SyscallN(comMethod(info, asyncStatusSlot), uintptr(info), uintptr(unsafe.Pointer(&state)))
		if int32(hr) < 0 || state > 1 {
			return false
		}
		if state == 1 {
			var result uint8
			hr, _, _ = syscall.SyscallN(comMethod(operation, asyncResultsSlot), uintptr(operation), uintptr(unsafe.Pointer(&result)))
			return int32(hr) >= 0 && result != 0
		}
		time.Sleep(10 * time.Millisecond)
	}
	syscall.SyscallN(comMethod(info, asyncCancelSlot), uintptr(info))
	return false
}

func (m *remoteMedia) play(editor *windowsEditTracker, action receiver.MediaAction) bool {
	source, _ := m.selected()
	if source == "" {
		return editor.playMedia(action)
	}
	slot := uintptr(0)
	switch action {
	case receiver.MediaPrevious:
		slot = 17
	case receiver.MediaNext:
		slot = 16
	case receiver.MediaPlayPause:
		slot = 20
	default:
		return false
	}
	result := false
	withMediaManager(func(manager unsafe.Pointer) {
		session := mediaSession(manager, source)
		if session == nil {
			return
		}
		defer releaseCOM(session)
		result = waitMediaBool(mediaGetObject(session, slot), time.Now().Add(time.Second))
	})
	return result
}

func (m *remoteMedia) seek(seconds int64) bool {
	if seconds < 0 || seconds > 7*24*3600 {
		return false
	}
	source, _ := m.selected()
	track := readWindowsMedia(source)
	if !track.CanSeek || seconds > track.Duration {
		return false
	}
	result := false
	withMediaManager(func(manager unsafe.Pointer) {
		session := mediaSession(manager, source)
		if session == nil {
			return
		}
		defer releaseCOM(session)
		if mediaString(session, 6) != track.Source {
			return
		}
		var operation unsafe.Pointer
		hr, _, _ := syscall.SyscallN(comMethod(session, 24), uintptr(session), uintptr(seconds*10000000), uintptr(unsafe.Pointer(&operation)))
		if int32(hr) >= 0 {
			result = waitMediaBool(operation, time.Now().Add(time.Second))
		}
	})
	return result
}

func (m *remoteMedia) cover() ([]byte, string) {
	m.mu.RLock()
	enabled := m.coverEnabled
	m.mu.RUnlock()
	if !enabled {
		return nil, ""
	}
	source, _ := m.selected()
	var image []byte
	var contentType string
	withMediaManager(func(manager unsafe.Pointer) {
		session := mediaSession(manager, source)
		if session == nil {
			return
		}
		defer releaseCOM(session)
		properties := waitMediaObject(mediaGetObject(session, 7), time.Now().Add(time.Second))
		if properties == nil {
			return
		}
		defer releaseCOM(properties)
		ref := mediaGetObject(properties, 15)
		if ref == nil {
			return
		}
		defer releaseCOM(ref)
		randomStream := waitMediaObject(mediaGetObject(ref, 6), time.Now().Add(time.Second))
		if randomStream == nil {
			return
		}
		defer releaseCOM(randomStream)
		var stream unsafe.Pointer
		hr, _, _ := mediaStreamOverRandom.Call(uintptr(randomStream), uintptr(unsafe.Pointer(&mediaIStream)), uintptr(unsafe.Pointer(&stream)))
		if int32(hr) < 0 || stream == nil {
			return
		}
		defer releaseCOM(stream)
		data := make([]byte, 2*1024*1024+1)
		var read uint32
		hr, _, _ = syscall.SyscallN(comMethod(stream, 3), uintptr(stream), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&read)))
		if int32(hr) < 0 || read == 0 || read > 2*1024*1024 {
			return
		}
		data = data[:read]
		mime := http.DetectContentType(data)
		if mime == "image/jpeg" || mime == "image/png" || mime == "image/gif" || mime == "image/webp" {
			image = data
			contentType = mime
		}
	})
	m.mu.RLock()
	stillAllowed := m.coverEnabled && m.source == source
	m.mu.RUnlock()
	if !stillAllowed {
		return nil, ""
	}
	return image, contentType
}
