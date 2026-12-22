package main

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"syncvoice/internal/locale"
	"syncvoice/internal/localui"
	"syncvoice/internal/receiver"
)

const browserCommand = "xdg-open"

type linuxKeyboard struct {
	path   string
	args   []string
	status localui.KeyboardStatus
}

func platformKeyboard() (localui.Keyboard, error) {
	keyboard := detectLinuxKeyboard()
	return localui.Keyboard{
		Type: keyboard.typeText, CaptureFocus: keyboard.captureFocus,
		Status: func() localui.KeyboardStatus { return keyboard.status },
	}, nil
}

func detectLinuxKeyboard() linuxKeyboard {
	session := os.Getenv("XDG_SESSION_TYPE")
	if session == "wayland" || (session != "x11" && os.Getenv("WAYLAND_DISPLAY") != "") {
		path, err := exec.LookPath("wtype")
		if err != nil {
			return linuxKeyboard{status: localui.KeyboardStatus{Message: locale.Text{
				Vi: "Cài wtype trong phiên Wayland hỗ trợ bàn phím ảo, hoặc dùng phiên X11 với xdotool.",
				En: "Install wtype on a Wayland session with virtual keyboard support, or use X11 with xdotool.",
			}}}
		}
		args := []string{"-d", "1", "-"}
		if runKeyboard(path, args, "", 2*time.Second) != receiver.Sent {
			return linuxKeyboard{status: localui.KeyboardStatus{Message: locale.Text{
				Vi: "wtype chưa kết nối được bàn phím ảo Wayland. Hãy kiểm tra compositor hoặc dùng phiên X11 với xdotool.",
				En: "wtype could not access the Wayland virtual keyboard. Check your compositor or use X11 with xdotool.",
			}}}
		}
		return linuxKeyboard{path, args, localui.KeyboardStatus{Message: locale.Text{
			Vi: "Sẵn sàng nhập chữ qua Wayland (wtype).",
			En: "Ready to type via Wayland (wtype).",
		}, Ready: true}}
	}

	if os.Getenv("DISPLAY") != "" {
		path, err := exec.LookPath("xdotool")
		if err != nil {
			return linuxKeyboard{status: localui.KeyboardStatus{Message: locale.Text{
				Vi: "Cài xdotool rồi mở lại StatHop trong phiên X11.",
				En: "Install xdotool and reopen StatHop in your X11 desktop session.",
			}}}
		}
		return linuxKeyboard{
			path, []string{"type", "--clearmodifiers", "--delay", "1", "--file", "-"},
			localui.KeyboardStatus{Message: locale.Text{
				Vi: "Sẵn sàng nhập chữ qua X11 (xdotool).",
				En: "Ready to type via X11 (xdotool).",
			}, Ready: true},
		}
	}
	return linuxKeyboard{status: localui.KeyboardStatus{Message: locale.Text{
		Vi: "Hãy mở StatHop từ Terminal trong phiên desktop Linux.",
		En: "Open StatHop from a Terminal in your Linux desktop session.",
	}}}
}

func (k linuxKeyboard) typeText(text string) receiver.Delivery {
	if !k.status.Ready {
		return receiver.Blocked
	}
	return runKeyboard(k.path, k.args, text, 4*time.Second)
}

func (k linuxKeyboard) captureFocus(ctx context.Context) receiver.FocusGuard {
	// The Wayland virtual keyboard protocol does not expose the focused window.
	if !k.status.Ready || len(k.args) == 0 || k.args[0] != "type" {
		return receiver.FocusGuard{}
	}
	window := k.focusedWindow(ctx)
	if window == 0 {
		return receiver.FocusGuard{}
	}
	return receiver.FocusGuard{Matches: func(ctx context.Context) bool { return k.focusedWindow(ctx) == window }}
}

func (k linuxKeyboard) focusedWindow(ctx context.Context) uint64 {
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	output, err := exec.CommandContext(ctx, k.path, "getwindowfocus").Output()
	if err != nil {
		return 0
	}
	id, _ := strconv.ParseUint(strings.TrimSpace(string(output)), 10, 64)
	return id
}

func runKeyboard(path string, args []string, text string, timeout time.Duration) receiver.Delivery {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, path, args...)
	command.Stdin = strings.NewReader(text)
	if err := command.Start(); err != nil {
		return receiver.Blocked
	}
	if err := command.Wait(); err != nil {
		return receiver.Uncertain
	}
	return receiver.Sent
}
