package main

import (
	"runtime"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

const eCapture = 1

// microphones are the connected recording devices of Windows.
type microphones interface {
	active() []string
	muted(id string) (muted, ok bool)
	mute(id string, muted bool) bool
}

// microphoneSwitch mutes every microphone, because a meeting may use another
// one than Windows does.
type microphoneSwitch struct {
	mu sync.Mutex
	// silenced are the microphones that StatHop muted. Only they are turned on
	// again, so one that was muted before stays muted.
	silenced []string
}

// apply reports whether all microphones are muted. Without an action it only
// reads. It fails when there is none or when Windows did not do it.
func (s *microphoneSwitch) apply(devices microphones, action receiver.MediaAction) (muted, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var loud, quiet []string
	read := func() bool {
		loud, quiet = nil, nil
		for _, id := range devices.active() {
			if muted, ok := devices.muted(id); ok && muted {
				quiet = append(quiet, id)
			} else if ok {
				loud = append(loud, id)
			}
		}
		return len(loud)+len(quiet) > 0
	}
	if !read() {
		return false, false
	}
	switch action {
	case receiver.MediaMicMute:
		for _, id := range loud {
			if devices.mute(id, true) && !slices.Contains(s.silenced, id) {
				s.silenced = append(s.silenced, id)
			}
		}
	case receiver.MediaMicUnmute:
		if len(loud) > 0 {
			break // One of them is on already.
		}
		back := slices.DeleteFunc(slices.Clone(quiet), func(id string) bool { return !slices.Contains(s.silenced, id) })
		if len(back) == 0 {
			back = quiet // Muted elsewhere, or before StatHop started.
		}
		for _, id := range back {
			devices.mute(id, false)
		}
		s.silenced = nil
	default:
		return len(loud) == 0, true
	}
	done := read() && (len(loud) == 0) == (action == receiver.MediaMicMute)
	return len(loud) == 0, done
}

type windowsMicrophones struct{}

func (s *microphoneSwitch) windows(action receiver.MediaAction) (muted, ok bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if win.FAILED(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) {
		return false, false
	}
	defer win.CoUninitialize()
	return s.apply(windowsMicrophones{}, action)
}

func (windowsMicrophones) active() []string {
	var enumerator, list unsafe.Pointer
	if win.FAILED(win.CoCreateInstance(&clsidMMDeviceEnumerator, nil, win.CLSCTX_INPROC_SERVER, &iidMMDeviceEnumerator, &enumerator)) || enumerator == nil {
		return nil
	}
	defer releaseCOM(enumerator)
	const activeOnly = 1
	hr, _, _ := syscall.SyscallN(comMethod(enumerator, 3), uintptr(enumerator), eCapture, activeOnly, uintptr(unsafe.Pointer(&list)))
	if int32(hr) < 0 || list == nil {
		return nil
	}
	defer releaseCOM(list)
	var count uint32
	if hr, _, _ = syscall.SyscallN(comMethod(list, 3), uintptr(list), uintptr(unsafe.Pointer(&count))); int32(hr) < 0 {
		return nil
	}
	var found []string
	for i := range min(count, 256) {
		var device unsafe.Pointer
		if hr, _, _ = syscall.SyscallN(comMethod(list, 4), uintptr(list), uintptr(i), uintptr(unsafe.Pointer(&device))); int32(hr) < 0 || device == nil {
			continue
		}
		var id *uint16
		if hr, _, _ = syscall.SyscallN(comMethod(device, 5), uintptr(device), uintptr(unsafe.Pointer(&id))); int32(hr) >= 0 && id != nil {
			found = append(found, windows.UTF16PtrToString(id))
			windows.CoTaskMemFree(unsafe.Pointer(id))
		}
		releaseCOM(device)
	}
	return found
}

func (windowsMicrophones) muted(id string) (bool, bool) {
	endpoint := volumeEndpoint(id)
	if endpoint == nil {
		return false, false
	}
	defer releaseCOM(endpoint)
	return readWindowsAudioMute(endpoint)
}

func (windowsMicrophones) mute(id string, muted bool) bool {
	endpoint := volumeEndpoint(id)
	if endpoint == nil {
		return false
	}
	defer releaseCOM(endpoint)
	return !win.FAILED(win.HRESULT(setWindowsAudioMute(endpoint, muted)))
}
