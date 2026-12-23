package main

import (
	"context"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	remoteBorderClass = windows.StringToUTF16Ptr("StatHop.RemoteControlBorder")
	remoteBorderProc  = windows.NewCallback(win.DefWindowProc)
	remoteBorderBrush = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush")
	remoteLayerAlpha  = user32.NewProc("SetLayeredWindowAttributes")
	remoteWindowRgn   = user32.NewProc("SetWindowRgn")
	remoteEnumMonitor = user32.NewProc("EnumDisplayMonitors")
	remoteMonitorProc = windows.NewCallback(func(_, _ uintptr, bounds *win.RECT, monitors *[]win.RECT) uintptr {
		*monitors = append(*monitors, *bounds)
		return 1
	})
)

// The border windows belong to the Walk UI thread and never receive focus or clicks.
type windowsRemoteBorder struct {
	brush    win.HBRUSH
	windows  []win.HWND
	monitors []win.RECT
}

func (b *windowsRemoteBorder) hide() {
	for _, hwnd := range b.windows {
		win.DestroyWindow(hwnd)
	}
	b.windows, b.monitors = nil, nil
}

func (b *windowsRemoteBorder) close() {
	b.hide()
	if b.brush != 0 {
		unregisterWindowClass.Call(uintptr(unsafe.Pointer(remoteBorderClass)), uintptr(win.GetModuleHandle(nil)))
		win.DeleteObject(win.HGDIOBJ(b.brush))
		b.brush = 0
	}
}

func (b *windowsRemoteBorder) show() {
	var monitors []win.RECT
	ok, _, _ := remoteEnumMonitor.Call(0, 0, remoteMonitorProc, uintptr(unsafe.Pointer(&monitors)))
	runtime.KeepAlive(&monitors)
	if ok == 0 || slices.Equal(monitors, b.monitors) {
		return
	}
	b.hide()
	instance := win.GetModuleHandle(nil)
	if b.brush == 0 {
		brush, _, _ := remoteBorderBrush.Call(0x00FCCF7D)
		if brush == 0 {
			return
		}
		class := win.WNDCLASSEX{HInstance: instance, LpszClassName: remoteBorderClass, HbrBackground: win.HBRUSH(brush), LpfnWndProc: remoteBorderProc}
		class.CbSize = uint32(unsafe.Sizeof(class))
		if win.RegisterClassEx(&class) == 0 {
			win.DeleteObject(win.HGDIOBJ(brush))
			return
		}
		b.brush = win.HBRUSH(brush)
	}
	for _, monitor := range monitors {
		hwnd := createRemoteBorder(monitor, instance)
		if hwnd == 0 {
			b.hide()
			return
		}
		b.windows = append(b.windows, hwnd)
	}
	b.monitors = monitors
}

func createRemoteBorder(monitor win.RECT, instance win.HINSTANCE) win.HWND {
	width, height := monitor.Right-monitor.Left, monitor.Bottom-monitor.Top
	const thickness = 4
	if width <= 2*thickness || height <= 2*thickness {
		return 0
	}
	const style = win.WS_EX_NOACTIVATE | win.WS_EX_LAYERED | win.WS_EX_TRANSPARENT | win.WS_EX_TOOLWINDOW
	hwnd := win.CreateWindowEx(style, remoteBorderClass, nil, win.WS_POPUP,
		monitor.Left, monitor.Top, width, height, 0, 0, instance, nil)
	if hwnd == 0 {
		return 0
	}
	outer := win.CreateRectRgn(0, 0, width, height)
	inner := win.CreateRectRgn(thickness, thickness, width-thickness, height-thickness)
	var regionSet uintptr
	if outer != 0 && inner != 0 && win.CombineRgn(outer, outer, inner, win.RGN_DIFF) != 0 {
		regionSet, _, _ = remoteWindowRgn.Call(uintptr(hwnd), uintptr(outer), 0)
	}
	if inner != 0 {
		win.DeleteObject(win.HGDIOBJ(inner))
	}
	if regionSet == 0 {
		if outer != 0 {
			win.DeleteObject(win.HGDIOBJ(outer))
		}
		win.DestroyWindow(hwnd)
		return 0
	}
	// SetWindowRgn takes ownership of outer on success.
	const alpha = 2 // LWA_ALPHA
	ok, _, _ := remoteLayerAlpha.Call(uintptr(hwnd), 0, 230, alpha)
	if ok == 0 || !win.SetWindowPos(hwnd, win.HWND_TOPMOST, 0, 0, 0, 0,
		win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW) {
		win.DestroyWindow(hwnd)
		return 0
	}
	return hwnd
}

func (d *desktop) refreshRemoteBorder() {
	watching := false
	if d.server != nil {
		_, watching = d.server.ScreenViewing()
	}
	if watching || d.remote.Border && d.server != nil && d.server.RemoteControlActive() {
		d.remoteBorder.show()
	} else {
		d.remoteBorder.hide()
	}
}

func (d *desktop) watchRemoteBorder(ctx context.Context) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.onUI(d.refreshRemoteBorder)
		}
	}
}
