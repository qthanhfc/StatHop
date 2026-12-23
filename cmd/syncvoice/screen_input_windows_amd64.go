package main

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

// inputHeld is set while StatHop asks on the PC whether a phone may see the
// screen. Phones then cannot move the mouse or type, so that none of them can
// press Allow by itself.
var inputHeld atomic.Bool

// injectInputs is the only place that sends mouse and keyboard input to Windows.
func injectInputs[T input | mouseInputPacket](inputs []T) int {
	if len(inputs) == 0 || inputHeld.Load() {
		return 0
	}
	count, _, _ := sendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	runtime.KeepAlive(inputs)
	return int(count)
}

const (
	mouseAbsolute    = 0x8000
	mouseVirtualDesk = 0x4000

	screenUnits = 65535 // positions in the picture run from 0 to this
)

// windowsScreenInput applies touches on the picture of the screen.
type windowsScreenInput struct {
	mu   sync.Mutex
	pad  windowsTrackpad // owns the buttons that a phone holds
	keys func([]input) int
	area func(screen int) (screenArea, desktop win.RECT, ok bool)
	// above tells whether the window at a point, or the active window, ignores
	// input from StatHop. Windows does not report that by itself.
	above func(point *win.POINT) bool
}

// screenElevated reaches the phone, which then explains why nothing happened.
const screenElevated = receiver.Delivery("elevated")

// windowIgnoresInput compares the rights of the program that owns a window with
// those of StatHop. The input is sent anyway, because this is only a hint.
func windowIgnoresInput(point *win.POINT) bool {
	window := win.GetForegroundWindow()
	if point != nil {
		window = win.WindowFromPoint(*point)
	}
	if window == 0 {
		return false
	}
	var process uint32
	if win.GetWindowThreadProcessId(window, &process); process == 0 || process == windows.GetCurrentProcessId() {
		return false
	}
	own, err := processIntegrity(windows.GetCurrentProcessId())
	if err != nil {
		return false
	}
	other, err := processIntegrity(process)
	if err != nil {
		// Windows does not show an administrator's program to other programs.
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	return other > own
}

func processIntegrity(id uint32) (uint32, error) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return 0, err
	}
	defer token.Close()
	buffer := make([]uint64, 32) // aligned for the structure inside
	size := uint32(len(buffer) * 8)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&buffer[0])), size, &size); err != nil {
		return 0, err
	}
	label := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buffer[0]))
	level := label.Label.Sid.SubAuthority(uint32(label.Label.Sid.SubAuthorityCount()) - 1)
	runtime.KeepAlive(buffer)
	return level, nil
}

func windowsScreenArea(screen int) (screenArea, desktop win.RECT, ok bool) {
	screens := windowsScreens()
	if screen < 0 || screen >= len(screens) {
		return win.RECT{}, win.RECT{}, false
	}
	desktop.Left, desktop.Top = win.GetSystemMetrics(win.SM_XVIRTUALSCREEN), win.GetSystemMetrics(win.SM_YVIRTUALSCREEN)
	desktop.Right = desktop.Left + win.GetSystemMetrics(win.SM_CXVIRTUALSCREEN)
	desktop.Bottom = desktop.Top + win.GetSystemMetrics(win.SM_CYVIRTUALSCREEN)
	return screens[screen], desktop, desktop.Right > desktop.Left && desktop.Bottom > desktop.Top
}

// screenPointer turns a position in the picture into the units of SendInput,
// which run from 0 to 65535 across all monitors together.
func screenPointer(x, y int, area, desktop win.RECT) mouseInputPacket {
	axis := func(position int, from, to, first, last int32) int32 {
		pixel := int64(from) + int64(position)*int64(to-from-1)/screenUnits - int64(first)
		size := int64(last - first)
		return int32(min(65535, (pixel*65536+size-1)/size))
	}
	return mouseInputPacket{mouse: mouseInput{
		dx:    axis(x, area.Left, area.Right, desktop.Left, desktop.Right),
		dy:    axis(y, area.Top, area.Bottom, desktop.Top, desktop.Bottom),
		flags: mouseMove | mouseAbsolute | mouseVirtualDesk,
	}}
}

var screenVirtualKeys = map[string]keyboardInput{
	"esc": {virtualKey: win.VK_ESCAPE}, "tab": {virtualKey: win.VK_TAB}, "enter": {virtualKey: win.VK_RETURN},
	"backspace": {virtualKey: win.VK_BACK}, "space": {virtualKey: win.VK_SPACE},
	"delete": {virtualKey: win.VK_DELETE, flags: keyEventExtended}, "win": {virtualKey: win.VK_LWIN, flags: keyEventExtended},
	"left": {virtualKey: win.VK_LEFT, flags: keyEventExtended}, "right": {virtualKey: win.VK_RIGHT, flags: keyEventExtended},
	"up": {virtualKey: win.VK_UP, flags: keyEventExtended}, "down": {virtualKey: win.VK_DOWN, flags: keyEventExtended},
	"home": {virtualKey: win.VK_HOME, flags: keyEventExtended}, "end": {virtualKey: win.VK_END, flags: keyEventExtended},
	"pageup": {virtualKey: win.VK_PRIOR, flags: keyEventExtended}, "pagedown": {virtualKey: win.VK_NEXT, flags: keyEventExtended},
	"ctrl": {virtualKey: win.VK_LCONTROL}, "alt": {virtualKey: win.VK_LMENU}, "shift": {virtualKey: win.VK_LSHIFT},
}

func screenKey(name string) (keyboardInput, bool) {
	if key, ok := screenVirtualKeys[name]; ok {
		return key, true
	}
	if number, ok := strings.CutPrefix(name, "f"); ok && number != "" {
		if n, err := strconv.Atoi(number); err == nil && n >= 1 && n <= 12 {
			return keyboardInput{virtualKey: uint16(win.VK_F1 + n - 1)}, true
		}
	}
	if len(name) == 1 && (name[0] >= 'a' && name[0] <= 'z' || name[0] >= '0' && name[0] <= '9') {
		code := name[0]
		if code >= 'a' {
			code -= 'a' - 'A' // Virtual key codes are the capital letters.
		}
		return keyboardInput{virtualKey: uint16(code)}, true
	}
	return keyboardInput{}, false
}

// screenKeyInputs presses the modifiers, then the key, and releases them in
// reverse order. All of them go to Windows in one call.
func screenKeyInputs(event receiver.ScreenEvent) []input {
	var down, up []input
	for _, name := range append(append([]string(nil), event.Mods...), event.Key) {
		key, ok := screenKey(name)
		if !ok {
			return nil
		}
		down = append(down, input{kind: inputKeyboard, keyboard: key})
		key.flags |= keyEventUp
		up = append([]input{{kind: inputKeyboard, keyboard: key}}, up...)
	}
	return append(down, up...)
}

func (s *windowsScreenInput) apply(screen int, events []receiver.ScreenEvent) receiver.Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := receiver.Sent
	for _, event := range events {
		// Look first: the click may open or close windows.
		ignored := s.ignored(screen, event)
		if result := s.one(screen, event); result != receiver.Sent {
			s.pad.release()
			return result
		}
		if ignored {
			result = screenElevated
		}
	}
	return result
}

func (s *windowsScreenInput) ignored(screen int, event receiver.ScreenEvent) bool {
	above := s.above
	if above == nil {
		above = windowIgnoresInput
	}
	switch event.Kind {
	case "key", "text":
		return above(nil)
	case "click", "down":
		if !event.At {
			return false
		}
		if area, _, ok := s.find(screen); ok {
			return above(&win.POINT{X: area.Left + int32(int64(event.X)*int64(area.Right-area.Left-1)/screenUnits),
				Y: area.Top + int32(int64(event.Y)*int64(area.Bottom-area.Top-1)/screenUnits)})
		}
	}
	return false
}

func (s *windowsScreenInput) find(screen int) (screenArea, desktop win.RECT, ok bool) {
	if s.area != nil {
		return s.area(screen)
	}
	return windowsScreenArea(screen)
}

func (s *windowsScreenInput) one(screen int, event receiver.ScreenEvent) receiver.Delivery {
	keyboard := s.keys
	if keyboard == nil {
		keyboard = sendKeyboardInputs
	}
	switch event.Kind {
	case "key", "text":
		inputs := unicodeInputs(event.Text)
		if event.Kind == "key" {
			inputs = screenKeyInputs(event)
		}
		if len(inputs) == 0 {
			return receiver.Blocked
		}
		switch count := keyboard(inputs); {
		case count == len(inputs):
			return receiver.Sent
		case count <= 0:
			return receiver.Blocked
		default:
			if event.Kind == "key" {
				// Do not leave a modifier pressed after a partial delivery.
				keyboard(inputs[len(inputs)/2:])
			}
			return receiver.Uncertain
		}
	}
	if event.At {
		area, desktop, ok := s.find(screen)
		if !ok || s.pad.inject([]mouseInputPacket{screenPointer(event.X, event.Y, area, desktop)}) != 1 {
			return receiver.Blocked
		}
	}
	if event.Kind == "point" {
		return receiver.Sent
	}
	if event.Kind == "click" {
		s.pad.release()
	}
	return s.pad.apply([]receiver.TrackpadEvent{{Kind: event.Kind, DX: event.DX, DY: event.DY, Button: event.Button}})
}

func (s *windowsScreenInput) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pad.release()
}
