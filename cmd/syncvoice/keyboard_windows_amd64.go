package main

import (
	"context"
	"os"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	sendInput                = user32.NewProc("SendInput")
	getGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	getWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	getAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
)

const (
	inputKeyboard      = 1
	keyEventUnicode    = 0x0004
	keyEventUp         = 0x0002
	guiMenuOrMoveFlags = 0x001e
)

type keyboardInput struct {
	virtualKey uint16
	scan       uint16
	flags      uint32
	time       uint32
	extraInfo  uintptr
}

// Win32 INPUT on x64 has an 8-byte header and a 32-byte union.
type input struct {
	kind     uint32
	_        uint32
	keyboard keyboardInput
	_        uint64
}

type guiThreadInfo struct {
	size   uint32
	flags  uint32
	active uintptr
	focus  uintptr
	other  [4]uintptr // capture, menu owner, move/size window and caret
	caret  [4]int32
}

func typeText(text string) receiver.Delivery {
	focus := foregroundFocus()
	if focus == 0 || modifierHeld() {
		return receiver.NoFocus
	}
	inputs := unicodeInputs(text)
	if len(inputs) == 0 || foregroundFocus() != focus {
		return receiver.NoFocus
	}
	switch sendKeyboardInputs(inputs) {
	case len(inputs):
		return receiver.Sent
	case 0:
		return receiver.Blocked
	default:
		return receiver.Uncertain
	}
}

func sendKeyboardInputs(inputs []input) int {
	return injectInputs(inputs)
}

func captureWindowsFocus(_ context.Context) receiver.FocusGuard {
	focus := foregroundFocus()
	if focus == 0 {
		return receiver.FocusGuard{}
	}
	return receiver.FocusGuard{Matches: func(context.Context) bool { return foregroundFocus() == focus }}
}

func unicodeInputs(text string) []input {
	units := utf16.Encode([]rune(text))
	inputs := make([]input, 0, len(units)*2)
	for _, unit := range units {
		inputs = append(inputs,
			input{kind: inputKeyboard, keyboard: keyboardInput{scan: unit, flags: keyEventUnicode}},
			input{kind: inputKeyboard, keyboard: keyboardInput{scan: unit, flags: keyEventUnicode | keyEventUp}},
		)
	}
	return inputs
}

func foregroundFocus() uintptr {
	var info guiThreadInfo
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := getGUIThreadInfo.Call(0, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.active == 0 || info.focus == 0 || info.flags&guiMenuOrMoveFlags != 0 {
		return 0
	}
	var processID uint32
	getWindowThreadProcessID.Call(info.focus, uintptr(unsafe.Pointer(&processID)))
	if processID == 0 || processID == uint32(os.Getpid()) {
		return 0
	}
	return info.focus
}

func modifierHeld() bool {
	for _, key := range [...]uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c} { // Shift, Ctrl, Alt, Windows
		state, _, _ := getAsyncKeyState.Call(key)
		if state&0x8000 != 0 {
			return true
		}
	}
	return false
}
