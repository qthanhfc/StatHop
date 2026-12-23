package main

import (
	"fmt"
	"runtime"
	"unicode/utf16"

	"github.com/ebitengine/purego"

	"syncvoice/internal/locale"
	"syncvoice/internal/localui"
	"syncvoice/internal/receiver"
)

const (
	browserCommand      = "/usr/bin/open"
	sessionEventTap     = 1
	combinedSession     = 0
	shiftCtrlAltCommand = 0x001e0000
	maxQuartzUnits      = 20
)

type quartzKeyboard struct {
	preflight func() bool
	request   func() bool
	flags     func(int32) uint64
	create    func(uintptr, uint16, bool) uintptr
	setFlags  func(uintptr, uint64)
	setText   func(uintptr, uintptr, *uint16)
	post      func(uint32, uintptr)
	release   func(uintptr)
}

func platformKeyboard() (localui.Keyboard, error) {
	keyboard := new(quartzKeyboard)
	const frameworks = "/System/Library/Frameworks/"
	graphics, err := purego.Dlopen(frameworks+"CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return localui.Keyboard{}, fmt.Errorf("open CoreGraphics: %w", err)
	}
	foundation, err := purego.Dlopen(frameworks+"CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		purego.Dlclose(graphics)
		return localui.Keyboard{}, fmt.Errorf("open CoreFoundation: %w", err)
	}

	symbols := []struct {
		handle uintptr
		name   string
		target any
	}{
		{graphics, "CGPreflightPostEventAccess", &keyboard.preflight},
		{graphics, "CGRequestPostEventAccess", &keyboard.request},
		{graphics, "CGEventSourceFlagsState", &keyboard.flags},
		{graphics, "CGEventCreateKeyboardEvent", &keyboard.create},
		{graphics, "CGEventSetFlags", &keyboard.setFlags},
		{graphics, "CGEventKeyboardSetUnicodeString", &keyboard.setText},
		{graphics, "CGEventPost", &keyboard.post},
		{foundation, "CFRelease", &keyboard.release},
	}
	for _, symbol := range symbols {
		address, err := purego.Dlsym(symbol.handle, symbol.name)
		if err != nil {
			purego.Dlclose(foundation)
			purego.Dlclose(graphics)
			return localui.Keyboard{}, fmt.Errorf("load %s: %w", symbol.name, err)
		}
		purego.RegisterFunc(symbol.target, address)
	}
	return localui.Keyboard{
		Type: keyboard.typeText, Status: keyboard.status, Enable: keyboard.enable,
		CaptureFocus: quartzFocusCapture(foundation, keyboard),
	}, nil
}

func (k *quartzKeyboard) status() localui.KeyboardStatus {
	if k.preflight() {
		return localui.KeyboardStatus{Message: locale.Text{
			Vi: "macOS đã cấp quyền nhập liệu.",
			En: "macOS has granted typing access.",
		}, Ready: true}
	}
	return localui.KeyboardStatus{Message: locale.Text{
		Vi: "Cấp quyền Trợ năng để StatHop chèn chữ vào ô đang nhập.",
		En: "Grant Accessibility access so StatHop can type in the active field.",
	}}
}

func (k *quartzKeyboard) enable() {
	if !k.request() {
		_ = openWith(browserCommand, "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")
	}
}

func (k *quartzKeyboard) typeText(text string) receiver.Delivery {
	if !k.preflight() {
		return receiver.Blocked
	}
	if k.flags(combinedSession)&shiftCtrlAltCommand != 0 {
		return receiver.NoFocus
	}

	units := utf16.Encode([]rune(text))
	started := false
	for len(units) > 0 {
		end := min(maxQuartzUnits, len(units))
		if end < len(units) && utf16.IsSurrogate(rune(units[end-1])) && units[end-1] <= 0xdbff {
			end--
		}
		if !k.postChunk(units[:end]) {
			if started {
				return receiver.Uncertain
			}
			return receiver.Blocked
		}
		started = true
		units = units[end:]
	}
	return receiver.Sent
}

func (k *quartzKeyboard) postChunk(units []uint16) bool {
	down := k.create(0, 0, true)
	if down == 0 {
		return false
	}
	defer k.release(down)
	up := k.create(0, 0, false)
	if up == 0 {
		return false
	}
	defer k.release(up)
	for _, event := range [...]uintptr{down, up} {
		k.setFlags(event, 0)
		k.setText(event, uintptr(len(units)), &units[0])
		k.post(sessionEventTap, event)
	}
	runtime.KeepAlive(units)
	return true
}
