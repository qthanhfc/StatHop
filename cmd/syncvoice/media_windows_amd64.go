package main

import (
	"math"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

var (
	getMediaWindowText      = user32.NewProc("GetWindowTextW")
	clsidMMDeviceEnumerator = win.CLSID{Data1: 0xbcde0395, Data2: 0xe52f, Data3: 0x467c, Data4: [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
	iidMMDeviceEnumerator   = win.IID{Data1: 0xa95664d2, Data2: 0x9614, Data3: 0x4f35, Data4: [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
	iidAudioEndpointVolume  = win.IID{Data1: 0x5cdf2c82, Data2: 0x841e, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0c, 0xf7, 0x40, 0x78, 0x22, 0x9a}}
)

const (
	eRender  = 0
	eConsole = 0

	// Vtable positions from mmdeviceapi.h and endpointvolume.h.
	mmDeviceEnumeratorGetDefaultAudioEndpoint = 4
	mmDeviceActivate                          = 3
	audioEndpointGetMasterVolumeLevelScalar   = 9
	audioEndpointSetMute                      = 14
	audioEndpointGetMute                      = 15
	audioEndpointVolumeStepUp                 = 17
	audioEndpointVolumeStepDown               = 18
)

func mediaKeyInputs(action receiver.MediaAction) []input {
	var key uint16
	switch action {
	case receiver.MediaPrevious:
		key = win.VK_MEDIA_PREV_TRACK
	case receiver.MediaPlayPause:
		key = win.VK_MEDIA_PLAY_PAUSE
	case receiver.MediaNext:
		key = win.VK_MEDIA_NEXT_TRACK
	default:
		return nil
	}
	return []input{
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: key, flags: win.KEYEVENTF_EXTENDEDKEY}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: key, flags: win.KEYEVENTF_EXTENDEDKEY | keyEventUp}},
	}
}

func playWindowsMedia(action receiver.MediaAction) bool {
	keys := mediaKeyInputs(action)
	if len(keys) == 0 || modifierHeld() {
		return false
	}
	sent := sendKeyboardInputs(keys)
	if sent == 1 {
		sendKeyboardInputs(keys[1:])
	}
	return sent == len(keys)
}

func (t *windowsEditTracker) playMedia(action receiver.MediaAction) bool {
	if (action != receiver.MediaPrevious && action != receiver.MediaNext) || modifierHeld() {
		return playWindowsMedia(action)
	}
	window := win.GetForegroundWindow()
	if !looksLikeYouTubeWindow(window) {
		return playWindowsMedia(action)
	}
	focus := foregroundFocus()
	t.mu.Lock()
	defer t.mu.Unlock()
	reply := t.request(map[string]any{"command": "youtube-playlist", "window": uintptr(window), "direction": string(action)})
	switch reply.Status {
	case "playlist_invoked":
		return true
	case "playlist_shortcut":
		if focus == 0 || win.GetForegroundWindow() != window || foregroundFocus() != focus || modifierHeld() {
			return false
		}
		return sendYouTubeTrackShortcut(action)
	case "playlist_blocked":
		return false
	default:
		return playWindowsMedia(action)
	}
}

func looksLikeYouTubeWindow(window win.HWND) bool {
	if window == 0 || pickerClass(window) != "Chrome_WidgetWin_1" {
		return false
	}
	var title [512]uint16
	getMediaWindowText.Call(uintptr(window), uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	return strings.Contains(windows.UTF16ToString(title[:]), " - YouTube")
}

func sendYouTubeTrackShortcut(action receiver.MediaAction) bool {
	// YouTube's playlist shortcuts are Shift+P and Shift+N.
	key := uint16('N')
	if action == receiver.MediaPrevious {
		key = 'P'
	}
	keys := []input{
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: win.VK_SHIFT}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: key}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: key, flags: keyEventUp}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: win.VK_SHIFT, flags: keyEventUp}},
	}
	sent := sendKeyboardInputs(keys)
	if sent > 0 && sent < len(keys) {
		release := keys[3:]
		if sent == 2 {
			release = keys[2:]
		}
		sendKeyboardInputs(release)
	}
	return sent == len(keys)
}

func comMethod(object unsafe.Pointer, slot uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(object)
	return *(*uintptr)(unsafe.Add(vtable, slot*unsafe.Sizeof(uintptr(0))))
}

func releaseCOM(object unsafe.Pointer) {
	syscall.SyscallN((*win.IUnknown)(object).LpVtbl.Release, uintptr(object))
}

// defaultVolumeEndpoint requires COM on the calling thread. The caller releases the endpoint.
func defaultVolumeEndpoint() unsafe.Pointer {
	return volumeEndpoint("")
}

func volumeEndpoint(id string) unsafe.Pointer {
	var enumerator unsafe.Pointer
	if win.FAILED(win.CoCreateInstance(&clsidMMDeviceEnumerator, nil, win.CLSCTX_INPROC_SERVER, &iidMMDeviceEnumerator, &enumerator)) || enumerator == nil {
		return nil
	}
	defer releaseCOM(enumerator)
	var device unsafe.Pointer
	var result uintptr
	if id == "" {
		result, _, _ = syscall.SyscallN(comMethod(enumerator, mmDeviceEnumeratorGetDefaultAudioEndpoint), uintptr(enumerator), eRender, eConsole, uintptr(unsafe.Pointer(&device)))
	} else {
		name, err := windows.UTF16PtrFromString(id)
		if err != nil {
			return nil
		}
		result, _, _ = syscall.SyscallN(comMethod(enumerator, 5), uintptr(enumerator), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&device)))
	}
	if win.FAILED(win.HRESULT(result)) || device == nil {
		return nil
	}
	defer releaseCOM(device)
	var endpoint unsafe.Pointer
	result, _, _ = syscall.SyscallN(comMethod(device, mmDeviceActivate), uintptr(device),
		uintptr(unsafe.Pointer(&iidAudioEndpointVolume)), win.CLSCTX_INPROC_SERVER, 0, uintptr(unsafe.Pointer(&endpoint)))
	if win.FAILED(win.HRESULT(result)) {
		return nil
	}
	return endpoint
}

func windowsAudio(action receiver.MediaAction) (receiver.MediaAudioState, bool) {
	return windowsAudioDevice("", action)
}

func windowsAudioDevice(id string, action receiver.MediaAction) (receiver.MediaAudioState, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if win.FAILED(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) {
		return receiver.MediaAudioState{}, false
	}
	defer win.CoUninitialize()
	endpoint := volumeEndpoint(id)
	if endpoint == nil {
		return receiver.MediaAudioState{}, false
	}
	defer releaseCOM(endpoint)
	var hr uintptr
	switch action {
	case receiver.MediaVolumeUp:
		hr, _, _ = syscall.SyscallN(comMethod(endpoint, audioEndpointVolumeStepUp), uintptr(endpoint), 0)
	case receiver.MediaVolumeDown:
		hr, _, _ = syscall.SyscallN(comMethod(endpoint, audioEndpointVolumeStepDown), uintptr(endpoint), 0)
	case receiver.MediaMute, receiver.MediaUnmute:
		hr = setWindowsAudioMute(endpoint, action == receiver.MediaMute)
	}
	if win.FAILED(win.HRESULT(hr)) {
		return receiver.MediaAudioState{}, false
	}
	var level float32
	result, _, _ := syscall.SyscallN(comMethod(endpoint, audioEndpointGetMasterVolumeLevelScalar), uintptr(endpoint), uintptr(unsafe.Pointer(&level)))
	if win.FAILED(win.HRESULT(result)) || !(level >= 0 && level <= 1) {
		return receiver.MediaAudioState{}, false
	}
	muted, ok := readWindowsAudioMute(endpoint)
	return receiver.MediaAudioState{Volume: int(math.Round(float64(level) * 100)), Muted: muted}, ok
}

func readWindowsAudioMute(endpoint unsafe.Pointer) (bool, bool) {
	var muted int32
	hr, _, _ := syscall.SyscallN(comMethod(endpoint, audioEndpointGetMute), uintptr(endpoint), uintptr(unsafe.Pointer(&muted)))
	return muted != 0, !win.FAILED(win.HRESULT(hr))
}

func setWindowsAudioMute(endpoint unsafe.Pointer, muted bool) uintptr {
	var flag uintptr
	if muted {
		flag = 1
	}
	hr, _, _ := syscall.SyscallN(comMethod(endpoint, audioEndpointSetMute), uintptr(endpoint), flag, 0)
	return hr
}
