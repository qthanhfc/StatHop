package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestImageDIBHasTopDownAlphaPixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 40})
	img.SetNRGBA(0, 1, color.NRGBA{R: 50, G: 60, B: 70, A: 80})
	data := imageDIB(img)
	if len(data) != 132 {
		t.Fatalf("DIB length = %d", len(data))
	}
	if size, height := binary.LittleEndian.Uint32(data), int32(binary.LittleEndian.Uint32(data[8:])); size != 124 || height != -2 {
		t.Fatalf("DIB header = %d bytes, height %d", size, height)
	}
	if !bytes.Equal(data[124:], []byte{30, 20, 10, 40, 70, 60, 50, 80}) {
		t.Fatalf("DIB pixel data = %v", data[124:])
	}
}
