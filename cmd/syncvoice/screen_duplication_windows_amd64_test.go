package main

import (
	"errors"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// The structures must have the sizes that Windows expects.
func TestDuplicationStructures(t *testing.T) {
	for name, size := range map[string][2]uintptr{
		"output": {unsafe.Sizeof(dxgiOutputDesc{}), 96}, "duplication": {unsafe.Sizeof(dxgiDuplicationDesc{}), 36},
		"frame": {unsafe.Sizeof(dxgiFrameInfo{}), 48}, "texture": {unsafe.Sizeof(d3dTextureDesc{}), 44}, "mapped": {unsafe.Sizeof(d3dMapped{}), 16},
	} {
		if size[0] != size[1] {
			t.Error(name, size)
		}
	}
}

// fakeDuplication answers like Windows, with a texture of the real graphics
// interface. Tests cannot use the real duplication, which Wine does not have.
type fakeDuplication struct {
	object    comObject
	functions [64]uintptr
	texture   *comObject
	presented int64
	result    uintptr
	calls     []string
}

var fakeDuplicationNow *fakeDuplication

var fakeAcquire = windows.NewCallback(func(this, timeout uintptr, info *dxgiFrameInfo, resource **comObject) uintptr {
	f := fakeDuplicationNow
	f.calls = append(f.calls, "acquire")
	if f.result != 0 {
		return f.result
	}
	const addReference = 1
	f.texture.call(addReference)
	info.presented, *resource = f.presented, f.texture
	return 0
})

var fakeDone = windows.NewCallback(func(this uintptr) uintptr {
	fakeDuplicationNow.calls = append(fakeDuplicationNow.calls, "release")
	return 0
})

func TestDuplicationReadsThePictureOfTheGraphicsCard(t *testing.T) {
	screens := windowsScreens()
	if len(screens) == 0 {
		t.Skip("no screen here")
	}
	adapter, output, err := findScreenOutput(screens[0])
	if err != nil {
		t.Skip("no graphics interface here:", err)
	}
	if _, _, err := findScreenOutput(win.RECT{Left: 7, Top: 7, Right: 9, Bottom: 9}); err == nil {
		t.Error("found a screen that does not exist")
	}
	// This picture has rows that the graphics card pads.
	d := &screenDuplication{area: win.RECT{Left: 100, Top: 50, Right: 100 + 333, Bottom: 50 + 21}}
	if err := d.open(adapter); err != nil {
		t.Skip("no graphics device here:", err)
	}
	var unused *comObject
	t.Log("the real duplication says", output.call(dxgiOutputDuplicate, uintptr(unsafe.Pointer(d.device)), uintptr(unsafe.Pointer(&unused))))
	unused.release()
	output.release()
	adapter.release()

	texture := func(seed byte) (*comObject, []byte) {
		pix := make([]byte, 333*21*4)
		for i := range pix {
			pix[i] = byte(i*7) + byte(i>>8) + seed
		}
		desc := d3dTextureDesc{width: 333, height: 21, mips: 1, layers: 1, format: dxgiFormatBGRA, samples: 1, bind: 8}
		first := d3dMapped{pixels: &pix[0], pitch: 333 * 4}
		var made *comObject
		if err := d.device.call(d3dDeviceCreateTexture, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&first)), uintptr(unsafe.Pointer(&made))); err != nil {
			t.Fatal(err)
		}
		return made, pix
	}
	fake := &fakeDuplication{}
	fakeDuplicationNow = fake
	fake.object.functions = &fake.functions
	fake.functions[duplicationAcquire], fake.functions[duplicationRelease], fake.functions[comRelease] = fakeAcquire, fakeDone, fakeDone
	d.duplication = &fake.object
	pixels := make([]byte, 333*21*4)

	fake.result = dxgiErrorTimeout
	if ok, err := d.update(pixels); ok || err != nil {
		t.Fatal("a picture before the first one", ok, err)
	}
	fake.result = 0
	var want []byte
	fake.texture, want = texture(1)
	if ok, err := d.update(pixels); ok || err != nil {
		t.Fatal("the mouse alone is not a picture", ok, err)
	}
	for seed := range byte(3) {
		fake.texture.release()
		fake.texture, want = texture(seed)
		fake.presented++
		if ok, err := d.update(pixels); !ok || err != nil || !slices.Equal(pixels, want) {
			t.Fatal("wrong picture", ok, err, slices.Equal(pixels, want))
		}
	}
	fake.result = dxgiErrorTimeout
	if ok, err := d.update(pixels); !ok || err != nil || !slices.Equal(pixels, want) {
		t.Fatal("the last picture is still right", ok, err)
	}
	if acquired, released := count(fake.calls, "acquire"), count(fake.calls, "release"); acquired != 6 || released != 4 {
		t.Fatal(fake.calls)
	}
	const accessLost = 0x887a0026
	fake.result = accessLost
	ok, err := d.update(pixels)
	if ok || !errors.Is(err, comError(accessLost)) {
		t.Fatal(ok, err)
	}
	fake.texture.release()

	// The duplicator falls back at once and does not ask again too often.
	opened := 0
	both := screenDuplicator{current: d, open: func(win.RECT) (*screenDuplication, error) { opened++; return nil, comError(0x80004001) }}
	area := d.area
	if both.update(area, pixels) || both.current != nil || both.problem == nil {
		t.Fatal("a lost duplication was kept")
	}
	both.update(area, pixels)
	if opened != 0 {
		t.Fatal("asked again at once")
	}
	for range 10 {
		both.retry = time.Time{}
		both.update(area, pixels)
	}
	if left := time.Until(both.retry); opened != 10 || left < 25*time.Second || left > 40*time.Second {
		t.Fatal(opened, left)
	}
}

func count(list []string, wanted string) (n int) {
	for _, item := range list {
		if item == wanted {
			n++
		}
	}
	return n
}
