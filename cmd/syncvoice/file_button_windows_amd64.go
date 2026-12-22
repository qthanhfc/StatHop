package main

import (
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	dropAreaBackground    = walk.RGB(232, 240, 249)
	buttonCommonControls  = windows.NewLazySystemDLL("comctl32.dll")
	setButtonSubclass     = buttonCommonControls.NewProc("SetWindowSubclass")
	removeButtonSubclass  = buttonCommonControls.NewProc("RemoveWindowSubclass")
	defaultButtonSubclass = buttonCommonControls.NewProc("DefSubclassProc")
	desktopButtonSubclass uintptr
)

func init() {
	desktopButtonSubclass = windows.NewCallback(desktopButtonWindowProc)
}

func styleChooseFilesButton(parent, button win.HWND) {
	setButtonSubclass.Call(uintptr(parent), desktopButtonSubclass, uintptr(button), 1)
}

func styleSettingsButton(button *walk.PushButton) {
	fitSettingsButton(button)
	setButtonSubclass.Call(uintptr(button.Parent().Handle()), desktopButtonSubclass, uintptr(button.Handle()), 0)
}

func fitSettingsButton(button *walk.PushButton) {
	label, err := windows.UTF16FromString(button.Text())
	if err != nil {
		return
	}
	dc := win.GetDC(button.Handle())
	if dc == 0 {
		return
	}
	defer win.ReleaseDC(button.Handle(), dc)
	font := win.HGDIOBJ(win.SendMessage(button.Handle(), win.WM_GETFONT, 0, 0))
	if font != 0 {
		previous := win.SelectObject(dc, font)
		defer win.SelectObject(dc, previous)
	}
	var bounds win.RECT
	win.DrawTextEx(dc, &label[0], int32(len(label)-1), &bounds, win.DT_SINGLELINE|win.DT_NOPREFIX|win.DT_CALCRECT, nil)
	width := max(96, button.IntTo96DPI(int(bounds.Right-bounds.Left))+24)
	_ = button.SetMinMaxSize(walk.Size{Width: width, Height: 34}, walk.Size{})
	button.RequestLayout()
}

// Custom drawing leaves input, focus, and assistive technology on the native button.
func desktopButtonWindowProc(window win.HWND, message uint32, wParam, lParam, button, folderIcon uintptr) uintptr {
	switch message {
	case win.WM_NOTIFY:
		draw := *(**win.NMCUSTOMDRAW)(unsafe.Pointer(&lParam))
		if draw != nil && uintptr(draw.Hdr.HwndFrom) == button && draw.Hdr.Code == win.NM_CUSTOMDRAW &&
			draw.DwDrawStage == win.CDDS_PREPAINT && paintDesktopButton(draw, folderIcon != 0) {
			return win.CDRF_SKIPDEFAULT
		}
	case win.WM_NCDESTROY:
		removeButtonSubclass.Call(uintptr(window), desktopButtonSubclass, button)
	}
	result, _, _ := defaultButtonSubclass.Call(uintptr(window), uintptr(message), wParam, lParam)
	return result
}

func paintDesktopButton(draw *win.NMCUSTOMDRAW, folderIcon bool) bool {
	contrast := win.HIGHCONTRAST{CbSize: uint32(unsafe.Sizeof(win.HIGHCONTRAST{}))}
	win.SystemParametersInfo(win.SPI_GETHIGHCONTRAST, contrast.CbSize, unsafe.Pointer(&contrast), 0)
	if contrast.DwFlags&win.HCF_HIGHCONTRASTON != 0 {
		return false
	}
	button := draw.Hdr.HwndFrom
	length := int32(win.SendMessage(button, win.WM_GETTEXTLENGTH, 0, 0))
	if length <= 0 {
		return false
	}
	label := make([]uint16, length+1)
	win.SendMessage(button, win.WM_GETTEXT, uintptr(len(label)), uintptr(unsafe.Pointer(&label[0])))
	fill, text, backgroundColor := desktopInk, desktopWhite, desktopWhite
	pressed, hover, disabled := walk.RGB(14, 21, 28), walk.RGB(56, 68, 81), walk.RGB(225, 229, 233)
	if folderIcon {
		fill, backgroundColor = desktopBlue, dropAreaBackground
		pressed, hover, disabled = walk.RGB(29, 74, 128), walk.RGB(38, 92, 155), walk.RGB(216, 226, 237)
	}
	switch {
	case draw.UItemState&win.CDIS_DISABLED != 0 || !win.IsWindowEnabled(button):
		fill, text = disabled, desktopMuted
	case draw.UItemState&win.CDIS_SELECTED != 0:
		fill = pressed
	case draw.UItemState&win.CDIS_HOT != 0:
		fill = hover
	}

	dc, bounds := draw.Hdc, draw.Rc
	saved := win.SaveDC(dc)
	if saved == 0 {
		return false
	}
	background := win.CreateBrushIndirect(&win.LOGBRUSH{LbColor: win.COLORREF(backgroundColor)})
	surface := win.CreateBrushIndirect(&win.LOGBRUSH{LbColor: win.COLORREF(fill)})
	dpi := int32(win.GetDpiForWindow(button))
	if dpi == 0 {
		dpi = 96
	}
	scale := func(px int32) int32 { return (px*dpi + 48) / 96 }
	defer func() {
		win.RestoreDC(dc, saved)
		win.DeleteObject(win.HGDIOBJ(background))
		win.DeleteObject(win.HGDIOBJ(surface))
	}()
	if background == 0 || surface == 0 {
		return false
	}
	win.SelectObject(dc, win.GetStockObject(win.NULL_PEN))
	win.SelectObject(dc, win.HGDIOBJ(background))
	win.Rectangle_(dc, bounds.Left, bounds.Top, bounds.Right, bounds.Bottom)
	win.SelectObject(dc, win.HGDIOBJ(surface))
	win.RoundRect(dc, bounds.Left, bounds.Top, bounds.Right, bounds.Bottom, scale(14), scale(14))

	if font := win.HGDIOBJ(win.SendMessage(button, win.WM_GETFONT, 0, 0)); font != 0 {
		win.SelectObject(dc, font)
	}
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, win.COLORREF(text))
	textFlags := uint32(win.DT_SINGLELINE | win.DT_NOPREFIX | win.DT_VCENTER | win.DT_END_ELLIPSIS)
	textBounds := win.RECT{Left: bounds.Left + scale(8), Top: bounds.Top, Right: bounds.Right - scale(8), Bottom: bounds.Bottom}
	if folderIcon {
		textBounds.Left = paintButtonFolderIcon(dc, bounds, label, length, text, scale)
	} else {
		textFlags |= win.DT_CENTER
	}
	win.DrawTextEx(dc, &label[0], length, &textBounds, textFlags, nil)
	if draw.UItemState&win.CDIS_FOCUS != 0 || win.GetFocus() == button {
		inset := scale(4)
		focus := win.RECT{Left: bounds.Left + inset, Top: bounds.Top + inset, Right: bounds.Right - inset, Bottom: bounds.Bottom - inset}
		win.DrawFocusRect(dc, &focus)
	}
	return true
}

func paintButtonFolderIcon(dc win.HDC, bounds win.RECT, label []uint16, length int32, text walk.Color, scale func(int32) int32) int32 {
	var measure win.RECT
	win.DrawTextEx(dc, &label[0], length, &measure, win.DT_SINGLELINE|win.DT_NOPREFIX|win.DT_CALCRECT, nil)
	left := bounds.Left + max(scale(8), (bounds.Right-bounds.Left-measure.Right-scale(22))/2)
	top := bounds.Top + (bounds.Bottom-bounds.Top-scale(12))/2
	folder := []win.POINT{
		{X: left, Y: top + scale(12)}, {X: left, Y: top},
		{X: left + scale(5), Y: top}, {X: left + scale(7), Y: top + scale(3)},
		{X: left + scale(14), Y: top + scale(3)}, {X: left + scale(14), Y: top + scale(12)},
		{X: left, Y: top + scale(12)},
	}
	if pen := win.ExtCreatePen(win.PS_GEOMETRIC|win.PS_SOLID|win.PS_ENDCAP_ROUND,
		uint32(scale(1)), &win.LOGBRUSH{LbColor: win.COLORREF(text)}, 0, nil); pen != 0 {
		old := win.SelectObject(dc, win.HGDIOBJ(pen))
		win.Polyline(dc, unsafe.Pointer(&folder[0]), int32(len(folder)))
		win.SelectObject(dc, old)
		win.DeleteObject(win.HGDIOBJ(pen))
	}
	return left + scale(22)
}
