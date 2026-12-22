package main

import (
	"sync/atomic"
	"testing"
	"unsafe"

	"syncvoice/internal/receiver"
)

func TestMouseInputsMatchWin32ABIAndSignedWheelDeltas(t *testing.T) {
	if unsafe.Sizeof(mouseInputPacket{}) != 40 || unsafe.Offsetof(mouseInputPacket{}.mouse) != 8 ||
		unsafe.Sizeof(mouseInput{}) != 32 || unsafe.Offsetof(mouseInput{}.extraInfo) != 24 {
		t.Fatal("Win32 MOUSEINPUT layout mismatch")
	}
	inputs, states, ok := buildMouseInputs([]receiver.TrackpadEvent{
		{Kind: "move", DX: -25, DY: 13}, {Kind: "scroll", DX: 120, DY: -240}, {Kind: "click", Button: "right"},
	}, 0)
	if !ok || len(inputs) != 5 || len(states) != 5 {
		t.Fatalf("inputs=%+v states=%v", inputs, states)
	}
	if inputs[0].mouse.dx != -25 || inputs[0].mouse.dy != 13 || inputs[0].mouse.flags != mouseMove {
		t.Fatal(inputs[0])
	}
	if int32(inputs[1].mouse.data) != -240 || inputs[1].mouse.flags != mouseWheel || inputs[2].mouse.flags != mouseHWheel {
		t.Fatal(inputs)
	}
	if inputs[3].mouse.flags != mouseRightDown || inputs[4].mouse.flags != mouseRightUp || states[4] != 0 {
		t.Fatal(inputs, states)
	}
}

func TestMouseReleaseOnlyReleasesSyntheticButtons(t *testing.T) {
	var sent [][]mouseInputPacket
	p := &windowsTrackpad{send: func(inputs []mouseInputPacket) int { sent = append(sent, inputs); return len(inputs) }}
	p.release()
	if len(sent) != 0 {
		t.Fatal("release injected an unowned mouse-up")
	}
	if p.apply([]receiver.TrackpadEvent{{Kind: "down", Button: "left"}}) != receiver.Sent {
		t.Fatal("down failed")
	}
	p.apply([]receiver.TrackpadEvent{{Kind: "down", Button: "left"}})
	if len(sent) != 1 {
		t.Fatal("repeated down injected again")
	}
	p.release()
	if len(sent) != 2 || len(sent[1]) != 1 || sent[1][0].mouse.flags != mouseLeftUp || p.owned != 0 {
		t.Fatal(sent, p.owned)
	}
	p.release()
	if len(sent) != 2 {
		t.Fatal("release was not idempotent")
	}
}

func TestPartialClickCleansUpTheDownEventWithoutClickingAgain(t *testing.T) {
	var sent [][]mouseInputPacket
	p := &windowsTrackpad{send: func(inputs []mouseInputPacket) int {
		sent = append(sent, inputs)
		if len(sent) == 1 {
			return 1
		}
		return len(inputs)
	}}
	if got := p.apply([]receiver.TrackpadEvent{{Kind: "click", Button: "left"}}); got != receiver.Uncertain {
		t.Fatal(got)
	}
	if len(sent) != 2 || len(sent[0]) != 2 || len(sent[1]) != 1 || sent[1][0].mouse.flags != mouseLeftUp || p.owned != 0 {
		t.Fatal(sent, p.owned)
	}
}

func TestPartialThreeFingerShortcutReleasesTabAndModifiers(t *testing.T) {
	var sent [][]mouseInputPacket
	p := &windowsTrackpad{send: func(inputs []mouseInputPacket) int {
		sent = append(sent, inputs)
		if len(sent) == 1 {
			return 2
		}
		return len(inputs)
	}}
	if result := p.apply([]receiver.TrackpadEvent{{Kind: "gesture", Key: "next-window"}}); result != receiver.Uncertain {
		t.Fatal(result)
	}
	if len(sent) != 2 || len(sent[1]) != 2 || p.owned != 0 {
		t.Fatalf("partial shortcut was not released: %v, %d", sent, p.owned)
	}
	first := *(*input)(unsafe.Pointer(&sent[1][0]))
	second := *(*input)(unsafe.Pointer(&sent[1][1]))
	if first.keyboard.virtualKey != 0x09 || first.keyboard.flags&keyEventUp == 0 || second.keyboard.virtualKey != 0xA4 || second.keyboard.flags&keyEventUp == 0 {
		t.Fatalf("incorrect cleanup: %+v %+v", first, second)
	}
}

func TestPendingMouseUpPreventsNewInputUntilCleanupSucceeds(t *testing.T) {
	var allow atomic.Bool
	allow.Store(true)
	p := &windowsTrackpad{send: func(inputs []mouseInputPacket) int {
		if !allow.Load() {
			return 0
		}
		return len(inputs)
	}}
	if p.apply([]receiver.TrackpadEvent{{Kind: "down", Button: "left"}}) != receiver.Sent {
		t.Fatal("down failed")
	}
	t.Cleanup(func() { allow.Store(true); p.release() })
	allow.Store(false)
	p.release()
	p.mu.Lock()
	dirty := p.releasing && p.owned == leftOwned
	p.mu.Unlock()
	if !dirty {
		t.Fatal("failed release lost ownership")
	}
	if p.apply([]receiver.TrackpadEvent{{Kind: "move", DX: 1}}) != receiver.Blocked {
		t.Fatal("input accepted before cleanup")
	}
	allow.Store(true)
	p.release()
	if p.releasing || p.owned != 0 || p.retry != nil {
		t.Fatal("cleanup did not complete")
	}
	if p.apply([]receiver.TrackpadEvent{{Kind: "click", Button: "right"}}) != receiver.Sent {
		t.Fatal("input did not recover")
	}
}

func TestMalformedMouseEventsAreRejectedBeforeAnyInjection(t *testing.T) {
	calls := 0
	p := &windowsTrackpad{send: func(inputs []mouseInputPacket) int { calls++; return len(inputs) }}
	if p.apply([]receiver.TrackpadEvent{{Kind: "move", DX: 1}, {Kind: "unknown"}}) != receiver.Blocked || calls != 0 {
		t.Fatal("part of an invalid frame was applied")
	}
	if p.apply([]receiver.TrackpadEvent{{Kind: "up", Button: "left"}, {Kind: "keepalive"}}) != receiver.Sent || calls != 0 {
		t.Fatal("unowned up or heartbeat injected native input")
	}
}

func TestTrackpadModifierPacketsAndPartialRelease(t *testing.T) {
	var sent [][]mouseInputPacket
	p := &windowsTrackpad{send: func(packets []mouseInputPacket) int {
		sent = append(sent, packets)
		if len(sent) == 1 {
			return 4
		}
		return len(packets)
	}}
	events := []receiver.TrackpadEvent{
		{Kind: "keyDown", Key: "ctrl"}, {Kind: "keyDown", Key: "alt"},
		{Kind: "keyDown", Key: "shift"}, {Kind: "keyDown", Key: "win"}, {Kind: "click", Button: "left"},
	}
	if unsafe.Sizeof(input{}) != unsafe.Sizeof(mouseInputPacket{}) || unsafe.Offsetof(input{}.keyboard) != unsafe.Offsetof(mouseInputPacket{}.mouse) {
		t.Fatal("INPUT union mismatch")
	}
	if result := p.apply(events); result != receiver.Uncertain {
		t.Fatal(result)
	}
	if len(sent) != 2 || len(sent[0]) != 6 || len(sent[1]) != 4 || p.owned != 0 {
		t.Fatal(sent, p.owned)
	}
	for i, vk := range []uint16{0xA2, 0xA4, 0xA0, 0x5B} {
		down := *(*input)(unsafe.Pointer(&sent[0][i]))
		up := *(*input)(unsafe.Pointer(&sent[1][3-i]))
		flags := uint32(0)
		if vk == 0x5B {
			flags = keyEventExtended
		}
		if down.kind != inputKeyboard || up.kind != inputKeyboard || down.keyboard.virtualKey != vk || up.keyboard.virtualKey != vk || down.keyboard.flags != flags || up.keyboard.flags != flags|keyEventUp {
			t.Fatal(down, up)
		}
	}
}
