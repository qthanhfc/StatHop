package main

import (
	"fmt"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const reopenMessage = win.WM_APP + 1

var (
	reopenWindowClass        = windows.StringToUTF16Ptr("StatHop.Reopen")
	oldReopenWindowClass     = windows.StringToUTF16Ptr("SyncVoice.Reopen") // Versions up to 1.0.
	findWindowEx             = user32.NewProc("FindWindowExW")
	allowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	unregisterWindowClass    = user32.NewProc("UnregisterClassW")
)

// The window belongs to the UI thread, so launch requests use the normal Walk message loop.
func listenForReopen(className *uint16, reopen func()) (func(), error) {
	class := win.WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
		HInstance:     win.GetModuleHandle(nil),
		LpszClassName: className,
		LpfnWndProc: windows.NewCallback(func(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
			if msg == reopenMessage {
				reopen()
				return 0
			}
			return win.DefWindowProc(hwnd, msg, wParam, lParam)
		}),
	}
	if win.RegisterClassEx(&class) == 0 {
		return nil, fmt.Errorf("register StatHop launch window: %w", windows.GetLastError())
	}
	unregister := func() {
		unregisterWindowClass.Call(uintptr(unsafe.Pointer(className)), uintptr(class.HInstance))
	}
	hwnd := win.CreateWindowEx(0, className, nil, 0, 0, 0, 0, 0, win.HWND_MESSAGE, 0, class.HInstance, nil)
	if hwnd == 0 {
		err := windows.GetLastError()
		unregister()
		return nil, fmt.Errorf("create StatHop launch window: %w", err)
	}
	return func() {
		win.DestroyWindow(hwnd)
		unregister()
	}, nil
}

func requestReopen(className *uint16) bool {
	hwnd, _, _ := findWindowEx.Call(uintptr(win.HWND_MESSAGE), 0, uintptr(unsafe.Pointer(className)), 0)
	if hwnd == 0 {
		return false
	}
	var processID uint32
	if win.GetWindowThreadProcessId(win.HWND(hwnd), &processID) == 0 {
		return false
	}
	// When the shell grants the new process foreground rights, pass them to the running one.
	allowSetForegroundWindow.Call(uintptr(processID))
	return win.PostMessage(win.HWND(hwnd), reopenMessage, 0, 0) != 0
}

func reopenRunningInstance() bool {
	// A second launch can see the mutex while the first is still building its window.
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		if requestReopen(reopenWindowClass) || requestReopen(oldReopenWindowClass) {
			return true
		}
	}
	return false
}
