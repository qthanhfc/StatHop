package screenview

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func noise(width, height int) Shot {
	random := rand.New(rand.NewPCG(1, 2))
	pix := make([]byte, width*height*4)
	for i := range pix {
		if i%4 != 3 {
			pix[i] = byte(random.Uint32())
		}
	}
	return Shot{Pix: pix, Width: width, Height: height}
}

func TestScaleAveragesEveryPixelOnce(t *testing.T) {
	for _, size := range [][3]int{{2688, 1242, 1920}, {2560, 1440, 1920}, {3840, 2160, 1280}, {101, 37, 40}, {41, 3, 40}} {
		shot := noise(size[0], size[1])
		var scaler Scaler
		small := scaler.Scale(shot, size[2])
		if small.Width != size[2] || small.Height != size[1]*size[2]/size[0] || !small.valid() {
			t.Fatal(size, small.Width, small.Height)
		}
		// Compare with a slow and exact calculation.
		for _, at := range [][2]int{{0, 0}, {small.Width - 1, small.Height - 1}, {small.Width / 2, small.Height / 3}, {small.Width / 3, small.Height - 1}} {
			left, right := float64(at[0])*float64(shot.Width)/float64(small.Width), float64(at[0]+1)*float64(shot.Width)/float64(small.Width)
			top, bottom := float64(at[1])*float64(shot.Height)/float64(small.Height), float64(at[1]+1)*float64(shot.Height)/float64(small.Height)
			for color := range 3 {
				sum := 0.0
				for y := int(top); y < shot.Height && float64(y) < bottom; y++ {
					for x := int(left); x < shot.Width && float64(x) < right; x++ {
						sum += float64(shot.Pix[(y*shot.Width+x)*4+color]) *
							(min(bottom, float64(y+1)) - max(top, float64(y))) * (min(right, float64(x+1)) - max(left, float64(x)))
					}
				}
				want := sum / (right - left) / (bottom - top)
				if got := float64(small.Pix[(at[1]*small.Width+at[0])*4+color]); got-want > 3 || want-got > 3 {
					t.Errorf("%v at %v color %d: got %v want %.1f", size, at, color, got, want)
				}
			}
		}
	}
	// A plain color stays exactly the same.
	plain := Shot{Pix: bytes.Repeat([]byte{255, 128, 1, 0}, 300*200), Width: 300, Height: 200}
	var scaler Scaler
	if small := scaler.Scale(plain, 211); !bytes.Equal(small.Pix, bytes.Repeat([]byte{255, 128, 1, 0}, 211*small.Height)) {
		t.Fatal("the color changed")
	}
	// A small screen is left alone.
	if same := scaler.Scale(plain, 300); &same.Pix[0] != &plain.Pix[0] {
		t.Fatal("copied")
	}
}

func TestScaleFollowsEveryChange(t *testing.T) {
	shot := noise(1000, 600)
	random := rand.New(rand.NewPCG(3, 4))
	var kept Scaler
	for range 60 {
		kept.Scale(shot, 640)
		for range random.IntN(4) {
			shot.Pix[random.IntN(1000*600)*4+random.IntN(3)] ^= 0xff
		}
		var fresh Scaler
		if !bytes.Equal(kept.Scale(shot, 640).Pix, fresh.Scale(shot, 640).Pix) {
			t.Fatal("an old part stayed")
		}
	}
}

func BenchmarkScale(b *testing.B) {
	shot := noise(2688, 1242)
	b.Run("moving", func(b *testing.B) {
		var scaler Scaler
		for b.Loop() {
			for i := 0; i < len(shot.Pix); i += 2688 * 4 * 8 {
				shot.Pix[i] ^= 1
			}
			scaler.Scale(shot, 1920)
		}
	})
	b.Run("quiet", func(b *testing.B) {
		var scaler Scaler
		for b.Loop() {
			scaler.Scale(shot, 1920)
		}
	})
}
