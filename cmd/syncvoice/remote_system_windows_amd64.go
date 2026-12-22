package main

import (
	"bytes"
	"image"
	"image/png"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"syncvoice/internal/receiver"
)

var remoteLockWorkStation = user32.NewProc("LockWorkStation")
var remoteSuspend = windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState")

func (m *remoteMedia) runSystem(action receiver.MediaAction) bool {
	if !m.systemAllowed(action) {
		return false
	}
	switch action {
	case receiver.MediaSystemLock:
		result, _, _ := remoteLockWorkStation.Call()
		return result != 0
	case receiver.MediaSystemDesktop:
		return launchShortcut(windowsMediaApp{Kind: "command", Target: "show-desktop"}) == nil
	case receiver.MediaSystemSleep:
		go remoteSuspend.Call(0, 0, 0)
		return true
	case receiver.MediaSystemShutdown:
		command := exec.Command("shutdown.exe", "/s", "/t", "30")
		command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return command.Start() == nil
	}
	return false
}

func captureRemoteScreen() []byte {
	// A Windows device context must be released on the thread that acquired it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	x, y := win.GetSystemMetrics(win.SM_XVIRTUALSCREEN), win.GetSystemMetrics(win.SM_YVIRTUALSCREEN)
	width, height := win.GetSystemMetrics(win.SM_CXVIRTUALSCREEN), win.GetSystemMetrics(win.SM_CYVIRTUALSCREEN)
	if width <= 0 || height <= 0 || int64(width)*int64(height) > 32000000 {
		return nil
	}
	screen := win.GetDC(0)
	if screen == 0 {
		return nil
	}
	defer win.ReleaseDC(0, screen)
	dc := win.CreateCompatibleDC(screen)
	if dc == 0 {
		return nil
	}
	defer win.DeleteDC(dc)
	bitmap := win.CreateCompatibleBitmap(screen, width, height)
	if bitmap == 0 {
		return nil
	}
	defer win.DeleteObject(win.HGDIOBJ(bitmap))
	previous := win.SelectObject(dc, win.HGDIOBJ(bitmap))
	if previous == 0 {
		return nil
	}
	ok := win.BitBlt(dc, 0, 0, width, height, screen, x, y, win.SRCCOPY|win.CAPTUREBLT)
	win.SelectObject(dc, previous)
	if !ok {
		return nil
	}
	imageData := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	info := win.BITMAPINFO{BmiHeader: win.BITMAPINFOHEADER{BiSize: uint32(unsafe.Sizeof(win.BITMAPINFOHEADER{})), BiWidth: width, BiHeight: -height, BiPlanes: 1, BiBitCount: 32}}
	if win.GetDIBits(dc, bitmap, 0, uint32(height), &imageData.Pix[0], &info, win.DIB_RGB_COLORS) != height {
		return nil
	}
	for i := 0; i < len(imageData.Pix); i += 4 {
		imageData.Pix[i], imageData.Pix[i+2] = imageData.Pix[i+2], imageData.Pix[i]
		imageData.Pix[i+3] = 255
	}
	var result bytes.Buffer
	if png.Encode(&result, imageData) != nil || result.Len() > 32*1024*1024 {
		return nil
	}
	return result.Bytes()
}
