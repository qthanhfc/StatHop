package main

import (
	"testing"
	"unsafe"
)

func TestUnicodeInputsMatchWin32ABI(t *testing.T) {
	if unsafe.Sizeof(input{}) != 40 || unsafe.Offsetof(input{}.keyboard) != 8 ||
		unsafe.Sizeof(keyboardInput{}) != 24 || unsafe.Offsetof(keyboardInput{}.extraInfo) != 16 ||
		unsafe.Sizeof(guiThreadInfo{}) != 72 {
		t.Fatal("Win32 INPUT or GUITHREADINFO layout mismatch")
	}
	inputs := unicodeInputs("ệ🌱")
	want := []uint16{0x1ec7, 0xd83c, 0xdf31}
	if len(inputs) != len(want)*2 {
		t.Fatalf("got %d keyboard events, want %d", len(inputs), len(want)*2)
	}
	for i, unit := range want {
		for j, flags := range []uint32{keyEventUnicode, keyEventUnicode | keyEventUp} {
			event := inputs[i*2+j]
			if event.kind != inputKeyboard || event.keyboard.scan != unit || event.keyboard.flags != flags || event.keyboard.virtualKey != 0 {
				t.Fatalf("unexpected keyboard event %+v", event)
			}
		}
	}
}
