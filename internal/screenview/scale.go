package screenview

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"sync"
	"sync/atomic"
)

// Scaler makes captures of a large screen smaller. Windows can do that too, but
// it needs longer than for the capture itself and repeats it for parts that did
// not change.
type Scaler struct {
	width, height int // of the capture
	before, out   []byte
	outWidth      int
	outHeight     int
	across, down  []span
}

// span is the part of a row or column that ends up in one pixel. The weights
// add up to 256.
type span struct {
	first   int
	weights []uint32
}

// band is the number of finished rows that are compared and drawn together.
const band = 16

func spans(from, to int) []span {
	list := make([]span, to)
	for i := range list {
		// Positions count in units of 1/to of a source pixel, so they are exact.
		start, end := i*from, (i+1)*from
		first, last := start/to, (end-1)/to
		weights := make([]uint32, last-first+1)
		sum, largest := 0, 0
		for j := range weights {
			covered := min(end, (first+j+1)*to) - max(start, (first+j)*to)
			weights[j] = uint32((covered*256 + from/2) / from)
			sum += int(weights[j])
			if weights[j] > weights[largest] {
				largest = j
			}
		}
		weights[largest] += uint32(256 - sum)
		list[i] = span{first, weights}
	}
	return list
}

// Scale returns the shot with at most the given width. The result stays valid
// until the next call.
func (s *Scaler) Scale(shot Shot, maxWidth int) Shot {
	if !shot.valid() || maxWidth <= 0 || shot.Width <= maxWidth {
		return shot
	}
	width, height := maxWidth, max(1, shot.Height*maxWidth/shot.Width)
	size := shot.Width * shot.Height * 4
	whole := s.width != shot.Width || s.height != shot.Height || s.outWidth != width
	if whole {
		*s = Scaler{width: shot.Width, height: shot.Height, before: make([]byte, size), out: make([]byte, width*height*4),
			outWidth: width, outHeight: height, across: spans(shot.Width, width), down: spans(shot.Height, height)}
	}
	var next atomic.Int64
	var group sync.WaitGroup
	for range max(1, runtime.GOMAXPROCS(0)-1) {
		group.Go(func() {
			var rows []uint32
			for {
				top := int(next.Add(1)-1) * band
				if top >= height {
					return
				}
				bottom := min(top+band, height)
				last := s.down[bottom-1]
				from, to := s.down[top].first*s.width*4, (last.first+len(last.weights))*s.width*4
				if whole || !bytes.Equal(shot.Pix[from:to], s.before[from:to]) {
					rows = s.draw(shot.Pix, top, bottom, rows)
				}
			}
		})
	}
	group.Wait()
	// Neighboring bands share a row, so remember the capture only after all of them.
	copy(s.before, shot.Pix[:size])
	return Shot{Pix: s.out, Width: width, Height: height}
}

// draw fills finished rows. Red and blue share one number while they are added
// up, which halves the work.
func (s *Scaler) draw(pix []byte, top, bottom int, rows []uint32) []uint32 {
	const mask, half = 0x00ff00ff, 0x00800080
	first, last := s.down[top].first, s.down[bottom-1]
	count := last.first + len(last.weights) - first
	if len(rows) < count*s.outWidth {
		rows = make([]uint32, count*s.outWidth)
	}
	for row := range count {
		source := pix[(first+row)*s.width*4:][:s.width*4]
		target := rows[row*s.outWidth:][:s.outWidth]
		for x := range target {
			part := &s.across[x]
			var outer, green uint32
			at := part.first * 4
			for _, weight := range part.weights {
				pixel := binary.LittleEndian.Uint32(source[at:])
				outer += (pixel & mask) * weight
				green += (pixel >> 8 & 0xff) * weight
				at += 4
			}
			target[x] = (outer+half)>>8&mask | (green+128)&0xff00
		}
	}
	for y := top; y < bottom; y++ {
		part := &s.down[y]
		target := s.out[y*s.outWidth*4:][:s.outWidth*4]
		for x := range s.outWidth {
			var outer, green uint32
			at := (part.first-first)*s.outWidth + x
			for _, weight := range part.weights {
				pixel := rows[at]
				outer += (pixel & mask) * weight
				green += (pixel >> 8 & 0xff) * weight
				at += s.outWidth
			}
			binary.LittleEndian.PutUint32(target[x*4:], (outer+half)>>8&mask|(green+128)&0xff00)
		}
	}
	return rows
}
