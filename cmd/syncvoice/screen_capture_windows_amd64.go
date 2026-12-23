package main

import (
	"errors"
	"runtime"
	"slices"
	"unsafe"

	"github.com/lxn/win"

	"syncvoice/internal/receiver"
	"syncvoice/internal/screenview"
)

var (
	screenOpenDesktop  = user32.NewProc("OpenInputDesktop")
	screenCloseDesktop = user32.NewProc("CloseDesktop")
	screenGetCursor    = user32.NewProc("GetCursorInfo")
)

type screenCursorInfo struct {
	size, flags uint32
	cursor      uintptr
	position    win.POINT
}

// windowsScreens lists the monitors in physical pixels: the main one first,
// then the others from left to right.
func windowsScreens() []win.RECT {
	var screens []win.RECT
	ok, _, _ := remoteEnumMonitor.Call(0, 0, remoteMonitorProc, uintptr(unsafe.Pointer(&screens)))
	runtime.KeepAlive(&screens)
	if ok == 0 {
		return nil
	}
	screens = slices.DeleteFunc(screens, func(r win.RECT) bool { return r.Right <= r.Left || r.Bottom <= r.Top })
	slices.SortStableFunc(screens, func(a, b win.RECT) int {
		main := func(r win.RECT) bool { return r.Left == 0 && r.Top == 0 }
		switch {
		case main(a) != main(b):
			if main(a) {
				return -1
			}
			return 1
		case a.Left != b.Left:
			return int(a.Left - b.Left)
		default:
			return int(a.Top - b.Top)
		}
	})
	return screens
}

// windowsHidesScreen reports the lock screen and administrator prompts. They
// run on a desktop of their own, which other programs can neither see nor use.
func windowsHidesScreen() bool {
	const switchDesktop = 0x0100
	desktop, _, _ := screenOpenDesktop.Call(0, 0, switchDesktop)
	if desktop == 0 {
		return true
	}
	screenCloseDesktop.Call(desktop)
	return false
}

// windowsScreenSource keeps one bitmap for the whole view. All of its drawing
// happens on one thread, because Windows ties device contexts to threads.
type windowsScreenSource struct {
	calls  chan func()
	dc     win.HDC
	bitmap win.HBITMAP
	old    win.HGDIOBJ
	pixels unsafe.Pointer
	width  int32
	height int32
}

func openWindowsScreen() (receiver.ScreenSource, error) {
	s := &windowsScreenSource{calls: make(chan func())}
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		for call := range s.calls {
			call()
		}
		s.drop()
	}()
	return s, nil
}

func (s *windowsScreenSource) Close() { close(s.calls) }

func (s *windowsScreenSource) Capture(screen, maxWidth int) (shot receiver.ScreenShot, err error) {
	done := make(chan struct{})
	s.calls <- func() {
		defer close(done)
		shot, err = s.capture(screen, maxWidth)
	}
	<-done
	return shot, err
}

func (s *windowsScreenSource) capture(index, maxWidth int) (receiver.ScreenShot, error) {
	screens := windowsScreens()
	if len(screens) == 0 {
		// Windows lists no monitors for a moment while they change.
		return receiver.ScreenShot{Blocked: true, CursorX: -1, CursorY: -1}, nil
	}
	index = max(0, min(index, len(screens)-1))
	shot := receiver.ScreenShot{Screen: index, Screens: len(screens), CursorX: -1, CursorY: -1}
	if windowsHidesScreen() {
		shot.Blocked = true
		return shot, nil
	}
	area := screens[index]
	fullWidth, fullHeight := area.Right-area.Left, area.Bottom-area.Top
	width, height := fullWidth, fullHeight
	if maxWidth > 0 && width > int32(maxWidth) {
		width = int32(maxWidth)
		height = max(1, int32(int64(fullHeight)*int64(maxWidth)/int64(fullWidth)))
	}
	source := win.GetDC(0)
	if source == 0 {
		shot.Blocked = true
		return shot, nil
	}
	defer win.ReleaseDC(0, source)
	if !s.prepare(source, width, height) {
		return shot, errors.New("no memory for the picture of the screen")
	}
	var ok bool
	if width == fullWidth {
		ok = win.BitBlt(s.dc, 0, 0, width, height, source, area.Left, area.Top, win.SRCCOPY|win.CAPTUREBLT)
	} else {
		win.SetStretchBltMode(s.dc, win.HALFTONE)
		ok = win.StretchBlt(s.dc, 0, 0, width, height, source, area.Left, area.Top, fullWidth, fullHeight, win.SRCCOPY|win.CAPTUREBLT)
	}
	if !ok {
		shot.Blocked = true
		return shot, nil
	}
	win.GdiFlush()
	shot.Shot = screenview.Shot{Pix: unsafe.Slice((*byte)(s.pixels), int(width)*int(height)*4), Width: int(width), Height: int(height)}
	cursor := screenCursorInfo{size: uint32(unsafe.Sizeof(screenCursorInfo{}))}
	const showing = 1
	if found, _, _ := screenGetCursor.Call(uintptr(unsafe.Pointer(&cursor))); found != 0 && cursor.flags&showing != 0 {
		p := cursor.position
		if p.X >= area.Left && p.X < area.Right && p.Y >= area.Top && p.Y < area.Bottom {
			shot.CursorX = int(int64(p.X-area.Left) * int64(width) / int64(fullWidth))
			shot.CursorY = int(int64(p.Y-area.Top) * int64(height) / int64(fullHeight))
		}
	}
	return shot, nil
}

func (s *windowsScreenSource) prepare(source win.HDC, width, height int32) bool {
	if s.bitmap != 0 && s.width == width && s.height == height {
		return true
	}
	s.drop()
	if s.dc = win.CreateCompatibleDC(source); s.dc == 0 {
		return false
	}
	header := win.BITMAPINFOHEADER{BiSize: uint32(unsafe.Sizeof(win.BITMAPINFOHEADER{})), BiWidth: width, BiHeight: -height, BiPlanes: 1, BiBitCount: 32}
	s.bitmap = win.CreateDIBSection(s.dc, &header, win.DIB_RGB_COLORS, &s.pixels, 0, 0)
	if s.bitmap == 0 || s.pixels == nil {
		s.drop()
		return false
	}
	s.old = win.SelectObject(s.dc, win.HGDIOBJ(s.bitmap))
	s.width, s.height = width, height
	return true
}

func (s *windowsScreenSource) drop() {
	if s.old != 0 {
		win.SelectObject(s.dc, s.old)
	}
	if s.bitmap != 0 {
		win.DeleteObject(win.HGDIOBJ(s.bitmap))
	}
	if s.dc != 0 {
		win.DeleteDC(s.dc)
	}
	s.old, s.bitmap, s.dc, s.pixels, s.width, s.height = 0, 0, 0, nil, 0, 0
}
