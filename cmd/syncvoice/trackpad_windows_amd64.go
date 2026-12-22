package main

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"syncvoice/internal/receiver"
)

const (
	mouseMove              = 0x0001
	mouseLeftDown          = 0x0002
	mouseLeftUp            = 0x0004
	mouseRightDown         = 0x0008
	mouseRightUp           = 0x0010
	mouseWheel             = 0x0800
	mouseHWheel            = 0x1000
	leftOwned        uint8 = 1
	rightOwned       uint8 = 2
	ctrlOwned        uint8 = 4
	altOwned         uint8 = 8
	shiftOwned       uint8 = 16
	winOwned         uint8 = 32
	tabOwned         uint8 = 64
	keyEventExtended       = 0x0001
)

type mouseInput struct {
	dx, dy    int32
	data      uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

type mouseInputPacket struct {
	kind  uint32
	_     uint32
	mouse mouseInput
}

type windowsTrackpad struct {
	mu         sync.Mutex
	owned      uint8
	releasing  bool
	retry      *time.Timer
	generation uint64
	send       func([]mouseInputPacket) int
}

func (p *windowsTrackpad) options() receiver.TrackpadOptions {
	return receiver.TrackpadOptions{Apply: p.apply, Release: p.release, Modifiers: true}
}

func sendMouseInputs(inputs []mouseInputPacket) int {
	count, _, _ := sendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	runtime.KeepAlive(inputs)
	return int(count)
}

func (p *windowsTrackpad) inject(inputs []mouseInputPacket) int {
	if p.send != nil {
		return p.send(inputs)
	}
	return sendMouseInputs(inputs)
}

func trackpadModifier(key string) (bit uint8, vk uint16, flags uint32) {
	switch key {
	case "ctrl":
		return ctrlOwned, 0xA2, 0
	case "alt":
		return altOwned, 0xA4, 0
	case "shift":
		return shiftOwned, 0xA0, 0
	case "win":
		return winOwned, 0x5B, keyEventExtended
	case "tab":
		return tabOwned, 0x09, 0
	default:
		return 0, 0, 0
	}
}

// Both types have the same Win32 INPUT header and 32-byte union on x64.
func trackpadKeyboardPacket(vk uint16, flags uint32) mouseInputPacket {
	p := input{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: vk, flags: flags}}
	return *(*mouseInputPacket)(unsafe.Pointer(&p))
}

func buildMouseInputs(events []receiver.TrackpadEvent, owned uint8) ([]mouseInputPacket, []uint8, bool) {
	var inputs []mouseInputPacket
	var states []uint8
	push := func(data mouseInput) {
		switch data.flags {
		case mouseLeftDown:
			owned |= leftOwned
		case mouseLeftUp:
			owned &^= leftOwned
		case mouseRightDown:
			owned |= rightOwned
		case mouseRightUp:
			owned &^= rightOwned
		}
		inputs = append(inputs, mouseInputPacket{mouse: data}) // INPUT_MOUSE == 0.
		states = append(states, owned)
	}
	for _, event := range events {
		switch event.Kind {
		case "move":
			if event.DX != 0 || event.DY != 0 {
				push(mouseInput{dx: event.DX, dy: event.DY, flags: mouseMove})
			}
		case "scroll":
			if event.DY != 0 {
				push(mouseInput{data: uint32(event.DY), flags: mouseWheel})
			}
			if event.DX != 0 {
				push(mouseInput{data: uint32(event.DX), flags: mouseHWheel})
			}
		case "click", "down", "up":
			var bit uint8
			var down, up uint32
			switch event.Button {
			case "left":
				bit, down, up = leftOwned, mouseLeftDown, mouseLeftUp
			case "right":
				bit, down, up = rightOwned, mouseRightDown, mouseRightUp
			default:
				return nil, nil, false
			}
			switch event.Kind {
			case "click":
				if owned&bit != 0 {
					return nil, nil, false
				}
				push(mouseInput{flags: down})
				push(mouseInput{flags: up})
			case "down":
				if owned&bit == 0 {
					push(mouseInput{flags: down})
				}
			case "up":
				if owned&bit != 0 {
					push(mouseInput{flags: up})
				}
			}
		case "keyDown", "keyUp":
			bit, vk, flags := trackpadModifier(event.Key)
			if bit == 0 {
				return nil, nil, false
			}
			if event.Kind == "keyDown" {
				if owned&bit != 0 {
					continue
				}
				owned |= bit
			} else {
				if owned&bit == 0 {
					continue
				}
				owned &^= bit
				flags |= keyEventUp
			}
			inputs = append(inputs, trackpadKeyboardPacket(vk, flags))
			states = append(states, owned)
		case "keepalive":
		case "gesture":
			if owned&(ctrlOwned|altOwned|shiftOwned|winOwned) != 0 {
				return nil, nil, false
			}
			keys := []string{"alt"}
			if event.Key == "previous-window" {
				keys = append(keys, "shift")
			}
			if event.Key == "task-view" {
				keys = []string{"win"}
			}
			if event.Key != "next-window" && event.Key != "previous-window" && event.Key != "task-view" {
				return nil, nil, false
			}
			for _, key := range keys {
				bit, vk, flags := trackpadModifier(key)
				owned |= bit
				inputs = append(inputs, trackpadKeyboardPacket(vk, flags))
				states = append(states, owned)
			}
			owned |= tabOwned
			inputs = append(inputs, trackpadKeyboardPacket(0x09, 0))
			states = append(states, owned)
			owned &^= tabOwned
			inputs = append(inputs, trackpadKeyboardPacket(0x09, keyEventUp))
			states = append(states, owned)
			for i := len(keys) - 1; i >= 0; i-- {
				bit, vk, flags := trackpadModifier(keys[i])
				owned &^= bit
				inputs = append(inputs, trackpadKeyboardPacket(vk, flags|keyEventUp))
				states = append(states, owned)
			}
		default:
			return nil, nil, false
		}
	}
	return inputs, states, true
}

func (p *windowsTrackpad) apply(events []receiver.TrackpadEvent) receiver.Delivery {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.releasing {
		return receiver.Blocked
	}
	inputs, states, ok := buildMouseInputs(events, p.owned)
	if !ok {
		return receiver.Blocked
	}
	if len(inputs) == 0 {
		return receiver.Sent
	}
	count := p.inject(inputs)
	if count > 0 && count <= len(states) {
		p.owned = states[count-1]
	}
	if count == len(inputs) {
		return receiver.Sent
	}
	// A partial click can leave its down event applied. Cleanup sends only up
	// events for buttons this adapter owns, never another click or movement.
	p.releaseLocked()
	if count == 0 {
		return receiver.Blocked
	}
	return receiver.Uncertain
}

func (p *windowsTrackpad) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.releaseLocked()
}

func (p *windowsTrackpad) releaseLocked() {
	p.generation++
	if p.retry != nil {
		p.retry.Stop()
		p.retry = nil
	}
	inputs, states, _ := buildMouseInputs([]receiver.TrackpadEvent{{Kind: "up", Button: "left"}, {Kind: "up", Button: "right"}, {Kind: "keyUp", Key: "tab"}, {Kind: "keyUp", Key: "win"}, {Kind: "keyUp", Key: "shift"}, {Kind: "keyUp", Key: "alt"}, {Kind: "keyUp", Key: "ctrl"}}, p.owned)
	if len(inputs) > 0 {
		count := p.inject(inputs)
		if count > 0 && count <= len(states) {
			p.owned = states[count-1]
		}
	}
	p.releasing = p.owned != 0
	if p.releasing {
		// Windows can temporarily refuse injected input. Do not accept a new
		// drag while cleanup is pending, and do not let an old retry release a
		// later, unrelated drag after cleanup succeeds.
		epoch := p.generation
		p.retry = time.AfterFunc(100*time.Millisecond, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.releasing && p.generation == epoch {
				p.releaseLocked()
			}
		})
	}
}
