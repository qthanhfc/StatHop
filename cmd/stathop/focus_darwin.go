package main

import (
	"context"

	"github.com/ebitengine/purego"

	"stathop/internal/receiver"
)

type quartzFocus struct {
	attribute  uintptr
	systemWide func() uintptr
	setTimeout func(uintptr, float32) int32
	copyValue  func(uintptr, uintptr, *uintptr) int32
	equal      func(uintptr, uintptr) bool
	release    func(uintptr)
	allowed    func() bool
}

func quartzFocusCapture(foundation uintptr, keyboard *quartzKeyboard) func(context.Context) receiver.FocusGuard {
	accessibility, err := purego.Dlopen(
		"/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
		purego.RTLD_NOW|purego.RTLD_LOCAL,
	)
	if err != nil {
		return nil
	}
	focus := &quartzFocus{release: keyboard.release, allowed: keyboard.preflight}
	var makeString func(uintptr, string, uint32) uintptr
	for _, symbol := range []struct {
		handle uintptr
		name   string
		target any
	}{
		{accessibility, "AXUIElementCreateSystemWide", &focus.systemWide},
		{accessibility, "AXUIElementSetMessagingTimeout", &focus.setTimeout},
		{accessibility, "AXUIElementCopyAttributeValue", &focus.copyValue},
		{foundation, "CFStringCreateWithCString", &makeString},
		{foundation, "CFEqual", &focus.equal},
	} {
		address, err := purego.Dlsym(symbol.handle, symbol.name)
		if err != nil {
			purego.Dlclose(accessibility)
			return nil
		}
		purego.RegisterFunc(symbol.target, address)
	}
	const utf8Encoding = 0x08000100 // kCFStringEncodingUTF8
	focus.attribute = makeString(0, "AXFocusedUIElement", utf8Encoding)
	if focus.attribute == 0 {
		purego.Dlclose(accessibility)
		return nil
	}
	return focus.capture
}

func (f *quartzFocus) capture(ctx context.Context) receiver.FocusGuard {
	element := f.focusedElement(ctx)
	if element == 0 {
		return receiver.FocusGuard{}
	}
	return receiver.FocusGuard{
		Matches: func(ctx context.Context) bool {
			current := f.focusedElement(ctx)
			if current == 0 {
				return false
			}
			defer f.release(current)
			return f.equal(element, current)
		},
		Release: func() { f.release(element) },
	}
}

func (f *quartzFocus) focusedElement(ctx context.Context) uintptr {
	if ctx.Err() != nil || !f.allowed() {
		return 0
	}
	system := f.systemWide()
	if system == 0 {
		return 0
	}
	defer f.release(system)
	// An unresponsive focused app must not hold open the translation request.
	f.setTimeout(system, 0.35)
	var element uintptr
	if f.copyValue(system, f.attribute, &element) != 0 {
		return 0
	}
	return element
}
