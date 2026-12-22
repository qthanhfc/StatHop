package phonemic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wave          = windows.NewLazySystemDLL("winmm.dll")
	waveCount     = wave.NewProc("waveOutGetNumDevs")
	waveCaps      = wave.NewProc("waveOutGetDevCapsW")
	waveOpen      = wave.NewProc("waveOutOpen")
	wavePrepare   = wave.NewProc("waveOutPrepareHeader")
	waveWrite     = wave.NewProc("waveOutWrite")
	waveUnprepare = wave.NewProc("waveOutUnprepareHeader")
	waveReset     = wave.NewProc("waveOutReset")
	waveClose     = wave.NewProc("waveOutClose")
)

type caps struct {
	mid, pid           uint16
	version            uint32
	name               [32]uint16
	formats            uint32
	channels, reserved uint16
	support            uint32
}
type header struct {
	data             *byte
	length, recorded uint32
	user             uintptr
	flags, loops     uint32
	next             uintptr
	reserved         uintptr
}
type buffer struct {
	bytes  [FrameSize]byte
	h      header
	queued bool
}
type cable struct {
	handle  uintptr
	buffers [4]buffer
	next    int
	pin     runtime.Pinner
}

var ErrCableMissing = errors.New("cannot find CABLE Input")

func OpenCable() (*cable, error) {
	n, _, _ := waveCount.Call()
	for id := uintptr(0); id < n; id++ {
		var c caps
		result, _, _ := waveCaps.Call(id, uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c))
		if result != 0 || !strings.HasPrefix(strings.ToLower(windows.UTF16ToString(c.name[:])), "cable input") {
			continue
		}
		// WAVEFORMATEX (PCM), expressed as packed bytes.
		var f [18]byte
		binary.LittleEndian.PutUint16(f[0:], 1)
		binary.LittleEndian.PutUint16(f[2:], 1)
		binary.LittleEndian.PutUint32(f[4:], Rate)
		binary.LittleEndian.PutUint32(f[8:], Rate*2)
		binary.LittleEndian.PutUint16(f[12:], 2)
		binary.LittleEndian.PutUint16(f[14:], 16)
		out := new(cable)
		result, _, _ = waveOpen.Call(uintptr(unsafe.Pointer(&out.handle)), id, uintptr(unsafe.Pointer(&f[0])), 0, 0, 0)
		if result != 0 {
			return nil, fmt.Errorf("cannot open CABLE Input (Windows code %d)", result)
		}
		out.pin.Pin(out)
		return out, nil
	}
	return nil, ErrCableMissing
}

func (c *cable) WriteFrame(data []byte) error {
	b := &c.buffers[c.next]
	h := &b.h
	if b.queued {
		until := time.Now().Add(350 * time.Millisecond)
		for atomic.LoadUint32(&h.flags)&1 == 0 {
			if time.Now().After(until) {
				return fmt.Errorf("audio output stalled")
			}
			time.Sleep(time.Millisecond)
		}
		code, _, _ := waveUnprepare.Call(c.handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
		if code != 0 {
			return fmt.Errorf("audio buffer cleanup failed (%d)", code)
		}
		b.queued = false
	}
	copy(b.bytes[:], data)
	*h = header{data: &b.bytes[0], length: uint32(len(b.bytes))}
	code, _, _ := wavePrepare.Call(c.handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
	if code != 0 {
		return fmt.Errorf("audio buffer prepare failed (%d)", code)
	}
	b.queued = true
	code, _, _ = waveWrite.Call(c.handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
	if code != 0 {
		return fmt.Errorf("audio playback failed (%d)", code)
	}
	c.next = (c.next + 1) % len(c.buffers)
	return nil
}

func (c *cable) Close() {
	waveReset.Call(c.handle)
	for i := range c.buffers {
		b := &c.buffers[i]
		if b.queued {
			waveUnprepare.Call(c.handle, uintptr(unsafe.Pointer(&b.h)), unsafe.Sizeof(b.h))
		}
	}
	if code, _, _ := waveClose.Call(c.handle); code == 0 {
		c.pin.Unpin()
	}
}
