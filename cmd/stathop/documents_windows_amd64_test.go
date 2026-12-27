package main

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/windows"
)

func TestFileDropListUsesAnAbsoluteUnicodePathAndDoubleTerminator(t *testing.T) {
	const path = `D:\Ảnh dự án\Báo cáo 📄.docx`
	data := fileDropList(path)
	if len(data) < 24 || binary.LittleEndian.Uint32(data) != 20 || binary.LittleEndian.Uint32(data[16:]) != 1 {
		t.Fatalf("invalid DROPFILES header: %v", data)
	}
	words := make([]uint16, (len(data)-20)/2)
	for i := range words {
		words[i] = binary.LittleEndian.Uint16(data[20+2*i:])
	}
	if got := windows.UTF16ToString(words); got != path || words[len(words)-1] != 0 || words[len(words)-2] != 0 {
		t.Fatalf("invalid clipboard path or terminators: %q / %v", got, words)
	}
	if fileDropList("relative.pdf") != nil {
		t.Fatal("relative file path accepted")
	}
}
