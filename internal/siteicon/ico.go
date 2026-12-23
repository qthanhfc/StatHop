package siteicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// icoPicture returns the best picture in a Windows icon file, or nil when the
// data is something else.
func icoPicture(data []byte) image.Image {
	if len(data) < 6 || binary.LittleEndian.Uint32(data) != 0x00010000 {
		return nil
	}
	var best image.Image
	bestScore := -1
	for i := range min(int(binary.LittleEndian.Uint16(data[4:])), 32) {
		if len(data) < 6+16*(i+1) {
			break
		}
		entry := data[6+16*i:]
		width, bits := int(entry[0]), int(binary.LittleEndian.Uint16(entry[6:]))
		if width == 0 {
			width = 256
		}
		size, offset := uint64(binary.LittleEndian.Uint32(entry[8:])), uint64(binary.LittleEndian.Uint32(entry[12:]))
		if offset+size > uint64(len(data)) {
			continue
		}
		// Prefer the smallest one that is large enough, then more colors.
		score := width*64 + bits
		if width >= Side {
			score = (1024-width)*64 + bits
		}
		if score <= bestScore {
			continue
		}
		if picture := icoEntry(data[offset : offset+size]); picture != nil {
			best, bestScore = picture, score
		}
	}
	return best
}

func icoEntry(data []byte) image.Image {
	if bytes.HasPrefix(data, []byte("\x89PNG")) {
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width > maxPixels || config.Height > maxPixels {
			return nil
		}
		picture, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		return picture
	}
	return icoBitmap(data)
}

// icoBitmap reads an uncompressed bitmap whose height covers the colors and the
// one-bit mask below them.
func icoBitmap(data []byte) image.Image {
	if len(data) < 40 {
		return nil
	}
	header := int64(binary.LittleEndian.Uint32(data))
	width, height := int(int32(binary.LittleEndian.Uint32(data[4:]))), int(int32(binary.LittleEndian.Uint32(data[8:])))/2
	bits := int(binary.LittleEndian.Uint16(data[14:]))
	compression, used := binary.LittleEndian.Uint32(data[16:]), int(binary.LittleEndian.Uint32(data[32:]))
	if header < 40 || header > int64(len(data)) || width < 1 || width > 256 || height < 1 || height > 256 || compression != 0 {
		return nil
	}
	colors := 0
	switch bits {
	case 1, 4, 8:
		colors = 1 << bits
		if used > 0 && used < colors {
			colors = used
		}
	case 24, 32:
	default:
		return nil
	}
	palette := data[header:]
	if len(palette) < colors*4 {
		return nil
	}
	pixels := palette[colors*4:]
	stride, maskStride := (width*bits+31)/32*4, (width+31)/32*4
	if len(pixels) < stride*height {
		return nil
	}
	mask := pixels[stride*height:]
	if len(mask) < maskStride*height {
		mask = nil
	}
	picture := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	for y := range height {
		row := pixels[(height-1-y)*stride:]
		for x := range width {
			var c color.NRGBA
			switch bits {
			case 32:
				c = color.NRGBA{row[x*4+2], row[x*4+1], row[x*4], row[x*4+3]}
				hasAlpha = hasAlpha || c.A != 0
			case 24:
				c = color.NRGBA{row[x*3+2], row[x*3+1], row[x*3], 255}
			default:
				index := int(row[x*bits/8]>>(8-bits-x*bits%8)) & (1<<bits - 1)
				if index >= colors {
					continue
				}
				c = color.NRGBA{palette[index*4+2], palette[index*4+1], palette[index*4], 255}
			}
			picture.SetNRGBA(x, y, c)
		}
	}
	if hasAlpha {
		return picture
	}
	for y := range height {
		for x := range width {
			alpha := byte(255)
			if mask != nil && mask[(height-1-y)*maskStride+x/8]>>(7-x%8)&1 == 1 {
				alpha = 0
			}
			picture.Pix[picture.PixOffset(x, y)+3] = alpha
		}
	}
	return picture
}
