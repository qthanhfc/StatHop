package screenview

import (
	"bytes"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"testing"
)

func blank(width, height int) Shot {
	return Shot{Pix: bytes.Repeat([]byte{40, 120, 200, 0}, width*height), Width: width, Height: height}
}

func fill(shot Shot, area image.Rectangle, blue, green, red byte) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			copy(shot.Pix[(y*shot.Width+x)*4:], []byte{blue, green, red, 0})
		}
	}
}

// screen applies updates the way the phone does.
type screen struct{ *image.RGBA }

func (s screen) apply(t *testing.T, patches []Patch) {
	t.Helper()
	for _, patch := range patches {
		picture, err := jpeg.Decode(bytes.NewReader(patch.JPEG))
		if err != nil || picture.Bounds().Size() != patch.Bounds.Size() || !patch.Bounds.In(s.Rect) {
			t.Fatal(patch.Bounds, err)
		}
		for y := range patch.Bounds.Dy() {
			for x := range patch.Bounds.Dx() {
				s.Set(patch.Bounds.Min.X+x, patch.Bounds.Min.Y+y, picture.At(x, y))
			}
		}
	}
}

func (s screen) distance(shot Shot) int {
	worst := 0
	for i := 0; i < len(shot.Pix); i += 4 {
		for c := range 3 {
			worst = max(worst, abs(int(s.Pix[i+c])-int(shot.Pix[i+2-c])))
		}
	}
	return worst
}

func abs(n int) int { return max(n, -n) }

func TestTheFirstUpdateCoversTheScreenAndKeepsItsColors(t *testing.T) {
	// The size is not a multiple of the tile size.
	shot := blank(1366, 768)
	fill(shot, image.Rect(100, 90, 700, 500), 20, 30, 230)
	view := screen{image.NewRGBA(image.Rect(0, 0, 1366, 768))}
	var encoder Encoder
	view.apply(t, encoder.Next(shot))
	for _, point := range []image.Point{{0, 0}, {1365, 767}, {400, 300}, {1365, 0}} {
		i := (point.Y*shot.Width + point.X) * 4
		got := view.RGBAAt(point.X, point.Y)
		if abs(int(got.R)-int(shot.Pix[i+2])) > 6 || abs(int(got.B)-int(shot.Pix[i])) > 6 || got.A != 255 {
			t.Error(point, got, shot.Pix[i:i+3])
		}
	}
	if patches := encoder.Next(shot); patches != nil {
		t.Fatal("an unchanged screen sent", len(patches))
	}
}

func TestOnlyChangedPartsAreSent(t *testing.T) {
	shot := blank(1920, 1080)
	var encoder Encoder
	encoder.Next(shot)
	fill(shot, image.Rect(300, 200, 330, 210), 255, 255, 255)
	patches := encoder.Next(shot)
	if len(patches) != 1 || patches[0].Bounds != image.Rect(256, 192, 384, 256) {
		t.Fatal(patches)
	}
	// Two places that are far apart stay two small pictures.
	fill(shot, image.Rect(0, 0, 5, 5), 1, 2, 3)
	fill(shot, image.Rect(1915, 1075, 1920, 1080), 1, 2, 3)
	patches = encoder.Next(shot)
	if len(patches) != 2 || patches[0].Bounds != image.Rect(0, 0, 64, 64) || patches[1].Bounds != image.Rect(1856, 1024, 1920, 1080) {
		t.Fatal(patches)
	}
}

func TestUpdatesAlwaysLeadToTheSamePicture(t *testing.T) {
	random := rand.New(rand.NewPCG(4, 7))
	shot := blank(700, 420)
	view := screen{image.NewRGBA(image.Rect(0, 0, 700, 420))}
	var encoder Encoder
	view.apply(t, encoder.Next(shot))
	for range 60 {
		for range 1 + random.IntN(4) {
			x, y := random.IntN(690), random.IntN(410)
			// Whole tiles of one color do not suffer from JPEG ringing.
			area := image.Rect(x/64*64, y/64*64, x/64*64+64*(1+random.IntN(6)), y/64*64+64*(1+random.IntN(4))).Intersect(image.Rect(0, 0, 700, 420))
			fill(shot, area, byte(random.IntN(256)), byte(random.IntN(256)), byte(random.IntN(256)))
		}
		view.apply(t, encoder.Next(shot))
		if worst := view.distance(shot); worst > 12 {
			t.Fatal("the pictures differ by", worst)
		}
	}
}

func TestMovingPicturesAreSharpenedWhenTheScreenIsQuiet(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	shot := blank(640, 384)
	var encoder Encoder
	encoder.Next(shot)
	for i := range shot.Pix {
		shot.Pix[i] = byte(random.IntN(256))
	}
	size := func(patches []Patch) (total int) {
		for _, patch := range patches {
			total += len(patch.JPEG)
		}
		return total
	}
	moving := size(encoder.Next(shot))
	// A short pause between two pictures of a video is not the end of it.
	for range quietCaptures - 1 {
		if patches := encoder.Next(shot); patches != nil {
			t.Fatal("sharpened too early")
		}
	}
	quiet := size(encoder.Next(shot))
	if moving == 0 || quiet <= moving*5/4 {
		t.Fatal(moving, quiet)
	}
	if patches := encoder.Next(shot); patches != nil {
		t.Fatal("sharpened twice")
	}
}

func TestResetAndNewSizesSendEverything(t *testing.T) {
	var encoder Encoder
	area := func(patches []Patch) (total int) {
		for _, patch := range patches {
			total += patch.Bounds.Dx() * patch.Bounds.Dy()
		}
		return total
	}
	encoder.Next(blank(800, 600))
	encoder.Reset()
	if got := area(encoder.Next(blank(800, 600))); got != 800*600 {
		t.Fatal(got)
	}
	if got := area(encoder.Next(blank(500, 900))); got != 500*900 {
		t.Fatal(got)
	}
	if encoder.Next(Shot{Pix: make([]byte, 10), Width: 5, Height: 5}) != nil || encoder.Next(Shot{}) != nil {
		t.Fatal("a damaged capture was sent")
	}
}

func BenchmarkFullScreen(b *testing.B) {
	random := rand.New(rand.NewPCG(1, 2))
	shot := blank(1920, 1080)
	for range 3000 {
		x, y := random.IntN(1900), random.IntN(1060)
		fill(shot, image.Rect(x, y, x+20, y+3), 0, 0, 0)
	}
	var encoder Encoder
	for b.Loop() {
		encoder.Reset()
		encoder.Next(shot)
	}
}

func BenchmarkQuietScreen(b *testing.B) {
	shot := blank(1920, 1080)
	var encoder Encoder
	encoder.Next(shot)
	for b.Loop() {
		encoder.Next(shot)
	}
}
