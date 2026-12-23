package main

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// The two small windows about viewing the screen: the question before a phone
// may watch, and the bar that stays while it does. Each runs on a thread of its
// own, so they work while the StatHop window is hidden in the tray or busy.

const (
	popupClose   = win.WM_APP + 7
	popupTick    = 1
	popupCheckID = 90

	popupBackground = win.COLORREF(0x1a1512) // blue, green, red
	popupLine       = win.COLORREF(0x352c26)
	popupInk        = win.COLORREF(0xefebe8)
	popupSoft       = win.COLORREF(0xb8aea6)
	popupControl    = win.COLORREF(0x251e1a)
	popupPressed    = win.COLORREF(0x3a302a)
	popupAccent     = win.COLORREF(0xfcd37d)
	popupOnAccent   = win.COLORREF(0x0c0907)
	popupStop       = win.COLORREF(0x7171f8)
)

var (
	popupClass    = windows.StringToUTF16Ptr("StatHop.ScreenPopup")
	popupRegister sync.Once
	popups        sync.Map // win.HWND to *popup
	popupRgn      = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateRoundRectRgn")
	popupDPI      = user32.NewProc("GetDpiForSystem")
)

type popupButton struct {
	id          int32
	text        string
	fill, ink   win.COLORREF
	bounds      [4]int32 // left, top, width and height at 96 dpi
	hwnd        win.HWND
	check, isOn bool
}

type popupText struct {
	text   func() string
	bounds [4]int32
	size   int32
	weight int32
	ink    win.COLORREF
	format uint32
}

type popup struct {
	title         string
	width, height int32
	bar           bool // stays at the top edge and never takes the focus
	dot           bool
	texts         []popupText
	buttons       []*popupButton
	pressed       func(id int32) // runs on the window's thread before it closes
	hwnd          win.HWND
	scale         float64
	fonts         map[[2]int32]win.HFONT
	mu            sync.Mutex
	closing       bool
	// Windows fills message while it calls popupProc. A variable of the loop could
	// move at that moment, because Go moves its stacks, and the message was lost.
	message win.MSG
}

func (p *popup) px(n int32) int32 { return int32(math.Round(float64(n) * p.scale)) }

// open returns at once. The window closes itself after a button was pressed.
func (p *popup) open() {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if !p.create() {
			p.mu.Lock()
			closing := p.closing
			p.mu.Unlock()
			if !closing {
				// Without the window nobody could agree or see who is watching.
				p.pressed(0)
			}
			return
		}
		message := &p.message
		for win.GetMessage(message, 0, 0, 0) > 0 {
			if win.IsDialogMessage(p.hwnd, message) {
				continue
			}
			win.TranslateMessage(message)
			win.DispatchMessage(message)
		}
		for _, font := range p.fonts {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}()
}

func (p *popup) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closing = true
	if p.hwnd != 0 {
		win.PostMessage(p.hwnd, popupClose, 0, 0)
	}
}

func (p *popup) create() bool {
	instance := win.GetModuleHandle(nil)
	popupRegister.Do(func() {
		class := win.WNDCLASSEX{HInstance: instance, LpszClassName: popupClass, LpfnWndProc: windows.NewCallback(popupProc),
			HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW))}
		class.CbSize = uint32(unsafe.Sizeof(class))
		win.RegisterClassEx(&class)
	})
	dpi, _, _ := popupDPI.Call()
	p.scale = max(1, float64(dpi)/96)
	p.fonts = make(map[[2]int32]win.HFONT)
	work := win.RECT{Right: win.GetSystemMetrics(win.SM_CXSCREEN), Bottom: win.GetSystemMetrics(win.SM_CYSCREEN)}
	width, height := p.px(p.width), p.px(p.height)
	left, top := (work.Right-width)/2, (work.Bottom-height)*2/5
	extended := uint32(win.WS_EX_TOPMOST | win.WS_EX_CONTROLPARENT)
	if p.bar {
		top = 0
		extended |= win.WS_EX_NOACTIVATE | win.WS_EX_TOOLWINDOW
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closing {
		return false
	}
	hwnd := win.CreateWindowEx(extended, popupClass, windows.StringToUTF16Ptr(p.title), win.WS_POPUP|win.WS_CLIPCHILDREN,
		left, top, width, height, 0, 0, instance, nil)
	if hwnd == 0 {
		return false
	}
	p.hwnd = hwnd
	popups.Store(hwnd, p)
	corner := uintptr(p.px(20))
	if region, _, _ := popupRgn.Call(0, 0, uintptr(width+1), uintptr(height+1), corner, corner); region != 0 {
		remoteWindowRgn.Call(uintptr(hwnd), region, 0) // Windows owns the region now.
	}
	for _, button := range p.buttons {
		button.hwnd = win.CreateWindowEx(0, windows.StringToUTF16Ptr("BUTTON"), windows.StringToUTF16Ptr(button.text),
			win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_OWNERDRAW,
			p.px(button.bounds[0]), p.px(button.bounds[1]), p.px(button.bounds[2]), p.px(button.bounds[3]),
			hwnd, win.HMENU(button.id), instance, nil)
	}
	win.SetTimer(hwnd, popupTick, 500, 0)
	if p.bar {
		win.ShowWindow(hwnd, win.SW_SHOWNOACTIVATE)
	} else {
		win.ShowWindow(hwnd, win.SW_SHOW)
		win.SetForegroundWindow(hwnd)
		win.SetFocus(p.buttons[0].hwnd)
		win.MessageBeep(win.MB_ICONQUESTION)
	}
	win.UpdateWindow(hwnd)
	return true
}

func popupProc(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
	value, _ := popups.Load(hwnd)
	p, _ := value.(*popup)
	if p == nil {
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	}
	switch message {
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		p.paint()
		return 0
	case win.WM_DRAWITEM:
		p.drawButton(*(**win.DRAWITEMSTRUCT)(unsafe.Pointer(&lParam)))
		return 1
	case win.WM_TIMER:
		win.InvalidateRect(hwnd, nil, false)
		return 0
	case win.WM_NCHITTEST:
		if p.bar {
			return win.HTCAPTION // Lets people move the bar away from their work.
		}
	case win.WM_COMMAND:
		p.command(int32(wParam & 0xffff))
		return 0
	case win.WM_CLOSE:
		if !p.bar {
			p.choose(win.IDCANCEL)
		}
		return 0
	case popupClose:
		win.DestroyWindow(hwnd)
		return 0
	case win.WM_DESTROY:
		win.KillTimer(hwnd, popupTick)
		p.mu.Lock()
		p.hwnd = 0
		p.mu.Unlock()
		popups.Delete(hwnd)
		win.PostQuitMessage(0)
		return 0
	}
	return win.DefWindowProc(hwnd, message, wParam, lParam)
}

func (p *popup) command(id int32) {
	if id == win.IDOK {
		// Enter presses the button that has the focus.
		id = 0
		for _, button := range p.buttons {
			if button.hwnd == win.GetFocus() {
				id = button.id
			}
		}
	}
	for _, button := range p.buttons {
		if button.id == id && button.check {
			button.isOn = !button.isOn
			win.InvalidateRect(button.hwnd, nil, false)
			return
		}
	}
	if id != 0 {
		p.choose(id)
	}
}

func (p *popup) choose(id int32) {
	if p.pressed != nil {
		pressed := p.pressed
		p.pressed = nil
		pressed(id)
	}
	win.DestroyWindow(p.hwnd)
}

func (p *popup) font(size, weight int32) win.HFONT {
	key := [2]int32{size, weight}
	if p.fonts[key] == 0 {
		face := win.LOGFONT{LfHeight: -p.px(size), LfWeight: weight, LfQuality: win.CLEARTYPE_QUALITY, LfCharSet: win.DEFAULT_CHARSET}
		copy(face.LfFaceName[:], windows.StringToUTF16("Segoe UI"))
		p.fonts[key] = win.CreateFontIndirect(&face)
	}
	return p.fonts[key]
}

func (p *popup) write(dc win.HDC, text string, area win.RECT, size, weight int32, ink win.COLORREF, format uint32) {
	units := windows.StringToUTF16(text)
	old := win.SelectObject(dc, win.HGDIOBJ(p.font(size, weight)))
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, ink)
	win.DrawTextEx(dc, &units[0], int32(len(units)-1), &area, format|win.DT_NOPREFIX, nil)
	win.SelectObject(dc, old)
}

func popupFill(dc win.HDC, area win.RECT, fill, line win.COLORREF, corner int32) {
	brush, _, _ := remoteBorderBrush.Call(uintptr(fill))
	pen := win.ExtCreatePen(win.PS_COSMETIC|win.PS_SOLID, 1, &win.LOGBRUSH{LbStyle: win.BS_SOLID, LbColor: line}, 0, nil)
	oldBrush, oldPen := win.SelectObject(dc, win.HGDIOBJ(brush)), win.SelectObject(dc, win.HGDIOBJ(pen))
	win.RoundRect(dc, area.Left, area.Top, area.Right, area.Bottom, corner, corner)
	win.SelectObject(dc, oldBrush)
	win.SelectObject(dc, oldPen)
	win.DeleteObject(win.HGDIOBJ(brush))
	win.DeleteObject(win.HGDIOBJ(pen))
}

func (p *popup) paint() {
	var info win.PAINTSTRUCT
	screen := win.BeginPaint(p.hwnd, &info)
	defer win.EndPaint(p.hwnd, &info)
	width, height := p.px(p.width), p.px(p.height)
	// Draw off screen first, so the running clock does not flicker.
	dc := win.CreateCompatibleDC(screen)
	bitmap := win.CreateCompatibleBitmap(screen, width, height)
	if dc == 0 || bitmap == 0 {
		return
	}
	old := win.SelectObject(dc, win.HGDIOBJ(bitmap))
	popupFill(dc, win.RECT{Left: -1, Top: -1, Right: width + 1, Bottom: height + 1}, popupBackground, popupBackground, 0)
	popupFill(dc, win.RECT{Right: width, Bottom: height}, popupBackground, popupLine, p.px(20))
	if p.dot {
		size, middle := p.px(9), height/2
		popupFill(dc, win.RECT{Left: p.px(16), Top: middle - size/2, Right: p.px(16) + size, Bottom: middle - size/2 + size}, popupStop, popupStop, size)
	}
	for _, text := range p.texts {
		b := text.bounds
		p.write(dc, text.text(), win.RECT{Left: p.px(b[0]), Top: p.px(b[1]), Right: p.px(b[0] + b[2]), Bottom: p.px(b[1] + b[3])}, text.size, text.weight, text.ink, text.format)
	}
	win.BitBlt(screen, 0, 0, width, height, dc, 0, 0, win.SRCCOPY)
	win.SelectObject(dc, old)
	win.DeleteObject(win.HGDIOBJ(bitmap))
	win.DeleteDC(dc)
}

func (p *popup) drawButton(item *win.DRAWITEMSTRUCT) {
	for _, button := range p.buttons {
		if button.id != int32(item.CtlID) {
			continue
		}
		area := item.RcItem
		focused := item.ItemState&win.ODS_FOCUS != 0
		popupFill(item.HDC, win.RECT{Left: -1, Top: -1, Right: area.Right + 1, Bottom: area.Bottom + 1}, popupBackground, popupBackground, 0)
		if button.check {
			size := p.px(18)
			top := (area.Bottom - size) / 2
			box := win.RECT{Left: p.px(2), Top: top, Right: p.px(2) + size, Bottom: top + size}
			fill, line := popupControl, popupSoft
			if button.isOn {
				fill, line = popupAccent, popupAccent
			}
			if focused {
				popupFill(item.HDC, win.RECT{Left: box.Left - 2, Top: box.Top - 2, Right: box.Right + 2, Bottom: box.Bottom + 2}, popupBackground, popupInk, p.px(8))
			}
			popupFill(item.HDC, box, fill, line, p.px(6))
			if button.isOn {
				pen := win.ExtCreatePen(win.PS_GEOMETRIC|win.PS_SOLID, uint32(max(2, p.px(2))), &win.LOGBRUSH{LbStyle: win.BS_SOLID, LbColor: popupOnAccent}, 0, nil)
				old := win.SelectObject(item.HDC, win.HGDIOBJ(pen))
				win.MoveToEx(item.HDC, int(box.Left+p.px(4)), int(box.Top+p.px(9)), nil)
				win.LineTo(item.HDC, box.Left+p.px(8), box.Top+p.px(13))
				win.LineTo(item.HDC, box.Left+p.px(14), box.Top+p.px(5))
				win.SelectObject(item.HDC, old)
				win.DeleteObject(win.HGDIOBJ(pen))
			}
			area.Left = box.Right + p.px(10)
			p.write(item.HDC, button.text, area, 14, 400, popupInk, win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS)
			return
		}
		fill, line := button.fill, button.fill
		if fill == popupControl {
			line = popupLine
		}
		if item.ItemState&win.ODS_SELECTED != 0 && fill == popupControl {
			fill = popupPressed
		}
		if focused {
			line = popupInk
		}
		popupFill(item.HDC, area, fill, line, p.px(12))
		p.write(item.HDC, button.text, area, 14, 600, button.ink, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
		return
	}
}

func popupClock(d time.Duration) string {
	seconds := max(0, int(d.Round(time.Second)/time.Second))
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
