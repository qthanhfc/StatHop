package main

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestScanTextClipboardData(t *testing.T) {
	data := scanTextClipboardData("TƯ DUY\n\n\tTiếng Việt\r\nDòng cuối 🙂")
	if len(data) < 2 || len(data)%2 != 0 {
		t.Fatalf("invalid clipboard buffer length %d", len(data))
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[2*i:])
	}
	if units[len(units)-1] != 0 || string(utf16.Decode(units[:len(units)-1])) != "TƯ DUY\r\n\r\n\tTiếng Việt\r\nDòng cuối 🙂" {
		t.Fatalf("unexpected clipboard text %q", string(utf16.Decode(units)))
	}
	if data := scanTextClipboardData("OCR\x00"); data != nil {
		t.Fatalf("clipboard text accepted an embedded terminator")
	}
}
