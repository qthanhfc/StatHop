package main

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"

	"stathop/internal/receiver"
)

func TestCoreGraphicsSymbolsAvailable(t *testing.T) {
	if _, err := platformKeyboard(); err != nil {
		t.Fatal(err)
	}
}

func TestQuartzTypingKeepsSurrogatePairInTheSameEvent(t *testing.T) {
	var downChunks [][]uint16
	var posted int
	keyboard := quartzKeyboard{
		preflight: func() bool { return true },
		flags:     func(int32) uint64 { return 0 },
		create: func(_ uintptr, _ uint16, down bool) uintptr {
			if down {
				return 1
			}
			return 2
		},
		setFlags: func(uintptr, uint64) {},
		setText: func(event, size uintptr, text *uint16) {
			if event == 1 {
				downChunks = append(downChunks, slices.Clone(unsafe.Slice(text, size)))
			}
		},
		post:    func(uint32, uintptr) { posted++ },
		release: func(uintptr) {},
	}
	prefix := strings.Repeat("ệ", maxQuartzUnits-1)
	const suffix = "🌱 Hà"
	if got := keyboard.typeText(prefix + suffix); got != receiver.Sent {
		t.Fatalf("delivery = %v", got)
	}
	if posted != 4 || len(downChunks) != 2 ||
		!slices.Equal(downChunks[0], utf16.Encode([]rune(prefix))) ||
		!slices.Equal(downChunks[1], utf16.Encode([]rune(suffix))) {
		t.Fatalf("Quartz posted %d events with text chunks %x", posted, downChunks)
	}
}
