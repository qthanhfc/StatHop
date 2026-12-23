// Package screenview turns captures of a computer screen into small picture
// updates. It sends only the parts that changed since the previous update.
package screenview

import (
	"bytes"
	"image"
	"image/jpeg"
	"runtime"
	"sync"
)

const (
	// tile is a multiple of 16, the block size of a JPEG with reduced color
	// resolution. Neighboring updates then meet without a visible seam.
	tile = 64
	// strip limits the height of one picture, so that a full update can use
	// every processor core.
	strip = 4 * tile

	sharpQuality  = 82
	motionQuality = 55
)

// Shot is a capture with 32-bit pixels in the order blue, green, red, unused.
type Shot struct {
	Pix           []byte
	Width, Height int
}

func (s Shot) valid() bool {
	return s.Width > 0 && s.Height > 0 && len(s.Pix) >= s.Width*s.Height*4
}

// Patch is a changed part of the screen as a JPEG picture.
type Patch struct {
	Bounds image.Rectangle
	JPEG   []byte
}

// Encoder remembers what one viewer has already received.
type Encoder struct {
	// Motion is the JPEG quality while much of the screen moves. Zero is the default.
	Motion int

	width, height int
	sent          []byte
	// soft marks tiles that were sent with less detail while much of the
	// screen was moving. They get a sharp copy once the screen is quiet.
	soft []bool
	// quiet counts captures without a change. Videos and scrolling pause for a
	// moment as well, and a sharp copy between two of their pictures is wasted.
	quiet int
}

const quietCaptures = 3

// Reset forgets the previous update, so the next one covers the whole screen.
func (e *Encoder) Reset() { e.width, e.height = 0, 0 }

// Next returns the changes since the last call, or nil when there are none.
func (e *Encoder) Next(shot Shot) []Patch {
	if !shot.valid() {
		return nil
	}
	columns, rows := (shot.Width+tile-1)/tile, (shot.Height+tile-1)/tile
	whole := shot.Width != e.width || shot.Height != e.height
	if whole {
		e.width, e.height = shot.Width, shot.Height
		e.sent = make([]byte, shot.Width*shot.Height*4)
		e.soft = make([]bool, columns*rows)
	}
	changed := make([]bool, columns*rows)
	count := 0
	for row := range rows {
		for column := range columns {
			if whole || !e.same(shot, e.tileBounds(column, row)) {
				changed[row*columns+column] = true
				count++
			}
		}
	}
	if count > 0 {
		e.quiet = 0
	} else if e.quiet++; e.quiet < quietCaptures {
		return nil
	}
	quality := sharpQuality
	moving := !whole && count*4 > len(changed)
	switch {
	case count == 0:
		// The screen is quiet. Sharpen what was sent in a hurry.
		for index, soft := range e.soft {
			if soft {
				changed[index] = true
				count++
			}
		}
		if count == 0 {
			return nil
		}
	case moving:
		quality = motionQuality
		if e.Motion > 0 {
			quality = e.Motion
		}
	}
	for index, now := range changed {
		if now {
			e.soft[index] = moving
			e.keep(shot, e.tileBounds(index%columns, index/columns))
		}
	}
	return e.encode(e.areas(changed, columns, rows), quality)
}

func (e *Encoder) tileBounds(column, row int) image.Rectangle {
	return image.Rect(column*tile, row*tile, min((column+1)*tile, e.width), min((row+1)*tile, e.height))
}

func (e *Encoder) same(shot Shot, bounds image.Rectangle) bool {
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		from, to := (y*e.width+bounds.Min.X)*4, (y*e.width+bounds.Max.X)*4
		if !bytes.Equal(shot.Pix[from:to], e.sent[from:to]) {
			return false
		}
	}
	return true
}

func (e *Encoder) keep(shot Shot, bounds image.Rectangle) {
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		from, to := (y*e.width+bounds.Min.X)*4, (y*e.width+bounds.Max.X)*4
		copy(e.sent[from:to], shot.Pix[from:to])
	}
}

// areas joins changed tiles into rectangles: first along a row, then with an
// equally wide rectangle above it.
func (e *Encoder) areas(changed []bool, columns, rows int) []image.Rectangle {
	var areas []image.Rectangle
	open := make(map[[2]int]int)
	for row := range rows {
		next := make(map[[2]int]int)
		for column := 0; column < columns; column++ {
			if !changed[row*columns+column] {
				continue
			}
			first := column
			for column+1 < columns && changed[row*columns+column+1] {
				column++
			}
			bounds := e.tileBounds(first, row).Union(e.tileBounds(column, row))
			key := [2]int{first, column}
			if above, ok := open[key]; ok && bounds.Max.Y-areas[above].Min.Y <= strip {
				areas[above].Max.Y = bounds.Max.Y
				next[key] = above
				continue
			}
			next[key] = len(areas)
			areas = append(areas, bounds)
		}
		open = next
	}
	return areas
}

func (e *Encoder) encode(areas []image.Rectangle, quality int) []Patch {
	patches := make([]Patch, len(areas))
	work := make(chan int)
	var group sync.WaitGroup
	for range min(len(areas), max(1, runtime.GOMAXPROCS(0)-1)) {
		group.Go(func() {
			for index := range work {
				patches[index] = Patch{Bounds: areas[index], JPEG: e.picture(areas[index], quality)}
			}
		})
	}
	for index := range areas {
		work <- index
	}
	close(work)
	group.Wait()
	return patches
}

func (e *Encoder) picture(bounds image.Rectangle, quality int) []byte {
	part := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := range bounds.Dy() {
		from := ((bounds.Min.Y+y)*e.width + bounds.Min.X) * 4
		source := e.sent[from : from+bounds.Dx()*4]
		target := part.Pix[y*part.Stride:][:len(source)]
		for i := 0; i < len(source); i += 4 {
			target[i], target[i+1], target[i+2], target[i+3] = source[i+2], source[i+1], source[i], 255
		}
	}
	var out bytes.Buffer
	// A buffer accepts every write, so encoding a valid picture cannot fail.
	_ = jpeg.Encode(&out, part, &jpeg.Options{Quality: quality})
	return out.Bytes()
}
