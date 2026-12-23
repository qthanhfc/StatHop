package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

func TestScreenPointerReachesEveryCorner(t *testing.T) {
	// The second monitor is above and left of the main one.
	desktop := win.RECT{Left: -1920, Top: -300, Right: 2560, Bottom: 1440}
	for _, area := range []win.RECT{{Right: 2560, Bottom: 1440}, {Left: -1920, Top: -300, Right: 0, Bottom: 780}} {
		for _, test := range []struct{ x, y, wantX, wantY int }{
			{0, 0, int(area.Left), int(area.Top)},
			{65535, 65535, int(area.Right) - 1, int(area.Bottom) - 1},
			{32768, 32768, int(area.Left+area.Right) / 2, int(area.Top+area.Bottom) / 2},
		} {
			mouse := screenPointer(test.x, test.y, area, desktop).mouse
			// Windows converts the position back like this.
			x := int(mouse.dx)*int(desktop.Right-desktop.Left)/65536 + int(desktop.Left)
			y := int(mouse.dy)*int(desktop.Bottom-desktop.Top)/65536 + int(desktop.Top)
			if max(x-test.wantX, test.wantX-x, y-test.wantY, test.wantY-y) > 1 || mouse.flags != mouseMove|mouseAbsolute|mouseVirtualDesk {
				t.Errorf("%v: got %d,%d want %d,%d", area, x, y, test.wantX, test.wantY)
			}
			if test.x != 32768 && (x != test.wantX || y != test.wantY) {
				t.Errorf("%v: the corner is missed: %d,%d", area, x, y)
			}
		}
	}
}

func screenInputTest() (*windowsScreenInput, *[]mouseInputPacket, *[]input) {
	var mouse []mouseInputPacket
	var keys []input
	s := &windowsScreenInput{
		above: func(*win.POINT) bool { return false },
		keys:  func(inputs []input) int { keys = append(keys, inputs...); return len(inputs) },
		area: func(int) (win.RECT, win.RECT, bool) {
			return win.RECT{Right: 1000, Bottom: 500}, win.RECT{Right: 1000, Bottom: 500}, true
		},
	}
	s.pad.send = func(inputs []mouseInputPacket) int { mouse = append(mouse, inputs...); return len(inputs) }
	return s, &mouse, &keys
}

func TestScreenTouchesBecomeMouseInput(t *testing.T) {
	s, mouse, _ := screenInputTest()
	flags := func() (list []uint32) {
		for _, packet := range *mouse {
			list = append(list, packet.mouse.flags)
		}
		*mouse = nil
		return list
	}
	const moveTo = mouseMove | mouseAbsolute | mouseVirtualDesk
	apply := func(events ...receiver.ScreenEvent) {
		t.Helper()
		if result := s.apply(0, events); result != receiver.Sent {
			t.Fatal(result)
		}
	}
	apply(receiver.ScreenEvent{Kind: "click", At: true, X: 100, Y: 100, Button: "right"})
	if got := flags(); !slices.Equal(got, []uint32{moveTo, mouseRightDown, mouseRightUp}) {
		t.Fatal(got)
	}
	apply(receiver.ScreenEvent{Kind: "down", At: true, Button: "left"}, receiver.ScreenEvent{Kind: "point", At: true, X: 500}, receiver.ScreenEvent{Kind: "scroll", DY: -120})
	// A click during a drag first lets go.
	apply(receiver.ScreenEvent{Kind: "click", Button: "left"})
	if got := flags(); !slices.Equal(got, []uint32{moveTo, mouseLeftDown, moveTo, mouseWheel, mouseLeftUp, mouseLeftDown, mouseLeftUp}) {
		t.Fatal(got)
	}
	apply(receiver.ScreenEvent{Kind: "down", Button: "left"})
	s.release()
	s.release()
	if got := flags(); !slices.Equal(got, []uint32{mouseLeftDown, mouseLeftUp}) {
		t.Fatal(got)
	}
}

func TestScreenKeysAreReleasedInReverse(t *testing.T) {
	s, _, keys := screenInputTest()
	if s.apply(0, []receiver.ScreenEvent{{Kind: "key", Key: "c", Mods: []string{"ctrl", "shift"}}}) != receiver.Sent {
		t.Fatal()
	}
	var got [][2]uint32
	for _, key := range *keys {
		got = append(got, [2]uint32{uint32(key.keyboard.virtualKey), key.keyboard.flags & keyEventUp})
	}
	want := [][2]uint32{{win.VK_LCONTROL, 0}, {win.VK_LSHIFT, 0}, {'C', 0}, {'C', keyEventUp}, {win.VK_LSHIFT, keyEventUp}, {win.VK_LCONTROL, keyEventUp}}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
	// Every key that the receiver lets through exists here.
	for _, name := range append([]string{"ctrl", "alt", "shift", "win"}, receiver.ScreenKeys...) {
		if key, ok := screenKey(name); !ok || key.virtualKey == 0 {
			t.Error(name)
		}
	}
	*keys = nil
	if s.apply(0, []receiver.ScreenEvent{{Kind: "text", Text: "ấ👋"}}) != receiver.Sent || len(*keys) != 6 {
		t.Fatal(len(*keys))
	}
}

func TestScreenInputTellsWhenAWindowIgnoresIt(t *testing.T) {
	s, mouse, keys := screenInputTest()
	var asked []string
	s.above = func(point *win.POINT) bool {
		if point == nil {
			asked = append(asked, "active")
		} else {
			asked = append(asked, fmt.Sprint(point.X, " ", point.Y))
		}
		return true
	}
	result := s.apply(0, []receiver.ScreenEvent{{Kind: "click", At: true, X: 65535, Y: 65535, Button: "left"}, {Kind: "point", At: true}, {Kind: "scroll", DY: 120}})
	if result != screenElevated || len(*mouse) != 5 {
		t.Fatal(result, len(*mouse))
	}
	if s.apply(0, []receiver.ScreenEvent{{Kind: "key", Key: "f5"}}) != screenElevated || len(*keys) != 2 || (*keys)[0].keyboard.virtualKey != win.VK_F5 {
		t.Fatal(*keys)
	}
	if !slices.Equal(asked, []string{"999 499", "active"}) {
		t.Fatal(asked)
	}
	// The real check runs and does not suspect ordinary programs.
	if level, err := processIntegrity(windows.GetCurrentProcessId()); err != nil || level == 0 {
		t.Fatal(level, err)
	}
	if windowIgnoresInput(nil) || windowIgnoresInput(&win.POINT{X: 5, Y: 5}) {
		t.Fatal("an ordinary window")
	}
}

func TestPhonesCannotAnswerTheQuestionThemselves(t *testing.T) {
	inputHeld.Store(true)
	defer inputHeld.Store(false)
	if sendMouseInputs([]mouseInputPacket{{mouse: mouseInput{flags: mouseMove}}}) != 0 || sendKeyboardInputs(unicodeInputs(" ")) != 0 {
		t.Fatal("input was sent while the question is open")
	}
}

func TestScreenSettingsStayWithinTheChoices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remote.json")
	os.WriteFile(path, []byte(`{"border":true,"idleMinutes":10,"trackpad":{"speed":2}}`), 0600)
	if got := readRemoteSettings(path).Screen; got != (screenSettings{IdleMinutes: 5}) || got.receiver().Enabled {
		t.Fatal("older settings switch the screen on:", got)
	}
	os.WriteFile(path, []byte(`{"idleMinutes":10,"screen":{"enabled":true,"idleMinutes":7}}`), 0600)
	if got := readRemoteSettings(path).Screen; got.Enabled || got.IdleMinutes != 5 {
		t.Fatal(got)
	}
	os.WriteFile(path, []byte(`{"idleMinutes":10,"screen":{"enabled":true,"viewOnly":true,"idleMinutes":0,"detail":"light"}}`), 0600)
	if got := readRemoteSettings(path).Screen.receiver(); !got.Enabled || !got.ViewOnly || got.Idle != 0 || got.Detail != 1280 {
		t.Fatal(got)
	}
}

func savePopup(t *testing.T, name string, shot receiver.ScreenShot) *image.RGBA {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, shot.Width, shot.Height))
	for i := 0; i < len(picture.Pix); i += 4 {
		picture.Pix[i], picture.Pix[i+1], picture.Pix[i+2], picture.Pix[i+3] = shot.Pix[i+2], shot.Pix[i+1], shot.Pix[i], 255
	}
	if dir := os.Getenv("SCREEN_TEST_DIR"); dir != "" {
		file, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(file, picture)
		file.Close()
	}
	return picture
}

// The question and the bar are shown for real, and photographed with the same
// code that sends the screen to the phone.
func TestScreenCaptureShowsTheQuestionAndTheBar(t *testing.T) {
	source, err := openWindowsScreen()
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	first, err := source.Capture(0, 0)
	if err != nil || first.Blocked || first.Width == 0 || first.Screens < 1 {
		t.Skip("no screen here", first.Blocked, err)
	}
	pressed := make(chan int32, 1)
	request := receiver.ScreenRequest{Device: receiver.Device{Label: "Pixel 9"}, CanControl: true, CanTrust: true, Expires: time.Now().Add(24 * time.Second)}
	question := screenQuestion(false, request)
	question.pressed = func(id int32) { pressed <- id }
	question.open()
	bar := screenBar(false, receiver.ScreenView{Device: receiver.Device{Label: "Pixel 9"}, Control: true, Since: time.Now().Add(-134 * time.Second)}, func() { pressed <- -1 })
	bar.open()
	handle := func(p *popup) win.HWND { p.mu.Lock(); defer p.mu.Unlock(); return p.hwnd }
	wait := func(what string, done func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	wait("the windows did not open", func() bool { return handle(question) != 0 && handle(bar) != 0 })
	time.Sleep(700 * time.Millisecond)
	shot, _ := source.Capture(0, 0)
	picture := savePopup(t, "question", shot)
	accent := 0
	for y := range shot.Height {
		for x := range shot.Width {
			if picture.RGBAAt(x, y) == (color.RGBA{0x7d, 0xd3, 0xfc, 255}) {
				accent++
			}
		}
	}
	if accent < 2000 {
		t.Error("the Allow button is not in the picture", accent)
	}
	small, _ := source.Capture(0, shot.Width/2)
	if small.Width != shot.Width/2 || small.Height != shot.Height/2 {
		t.Error(small.Width, small.Height)
	}

	// Ticking the box keeps the question open; the button answers it.
	win.SendMessage(handle(question), win.WM_COMMAND, popupCheckID, 0)
	if !question.buttons[3].isOn {
		t.Error("the box is not ticked")
	}
	time.Sleep(100 * time.Millisecond)
	shot, _ = source.Capture(0, 0)
	savePopup(t, "ticked", shot)
	win.PostMessage(handle(question), win.WM_COMMAND, screenAllowID, 0)
	if id := <-pressed; id != screenAllowID {
		t.Error(id)
	}
	wait("the question stayed", func() bool { return handle(question) == 0 })
	// Closing the bar from the program is not the same as pressing Stop.
	bar.close()
	wait("the bar stayed", func() bool { return handle(bar) == 0 })
	select {
	case id := <-pressed:
		t.Error("closed as", id)
	default:
	}
	// Enter presses the focused button, which refuses.
	second := screenQuestion(true, receiver.ScreenRequest{Device: receiver.Device{Label: "A phone with quite a long name for a title"}, Expires: time.Now().Add(9 * time.Second)})
	second.pressed = func(id int32) { pressed <- id }
	second.open()
	wait("the window did not open", func() bool { return handle(second) != 0 })
	time.Sleep(300 * time.Millisecond)
	shot, _ = source.Capture(0, 0)
	savePopup(t, "english", shot)
	win.PostMessage(second.buttons[0].hwnd, win.WM_KEYDOWN, win.VK_RETURN, 0)
	if id := <-pressed; id != win.IDCANCEL {
		t.Error(id)
	}
}

// From the request of a phone to the first picture, with the real window.
func TestScreenViewStartsAfterAllowIsPressed(t *testing.T) {
	if windowsHidesScreen() {
		t.Skip("no screen here")
	}
	d := &desktop{}
	d.screen.configure(screenSettings{Enabled: true, IdleMinutes: 5})
	options := d.screenOptions()
	options.Changed = nil
	options.Ask = func(server *receiver.Server, request receiver.ScreenRequest) { go d.askScreen(server, request) }
	server, err := receiver.Listen(netip.MustParseAddr("127.0.0.1"), "PC", func(string) receiver.Delivery { return receiver.Sent }, nil,
		receiver.SendOptions{Screen: options, Trackpad: d.trackpad.options()})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	address, _ := server.NewPairing()
	_, code, _ := strings.Cut(address, "#")
	token := strings.Repeat("q", 32)
	post := func(path, body string) (string, string) {
		t.Helper()
		request, _ := http.NewRequest("POST", server.Origin()+path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, _ := io.ReadAll(response.Body)
		return response.Header.Get("Content-Type"), string(content)
	}
	post("/api/pair", `{"code":"`+code+`","token":"`+token+`"}`)
	const id = "AAAAAAAAAAAAAAAAAAAAAA"
	key := strings.Repeat("A", 42) + "k"
	if _, reply := post("/api/screen/start", `{"id":"`+id+`","key":"`+key+`"}`); !strings.Contains(reply, "pending") {
		t.Fatal(reply)
	}
	press := func(button int32) {
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			d.screen.mu.Lock()
			question := d.screen.question
			d.screen.mu.Unlock()
			if question == nil {
				continue
			}
			question.mu.Lock()
			hwnd := question.hwnd
			question.mu.Unlock()
			if hwnd != 0 {
				if !inputHeld.Load() {
					t.Error("phones can still click while the question is open")
				}
				win.PostMessage(hwnd, win.WM_COMMAND, uintptr(button), 0)
				return
			}
		}
		t.Error("no question")
	}
	go press(screenAllowID)
	if _, reply := post("/api/screen/pictures", `{"id":"`+id+`","wait":true}`); !strings.Contains(reply, `"active"`) || !strings.Contains(reply, `"control":true`) {
		t.Fatal(reply)
	}
	if inputHeld.Load() {
		t.Error("input stays held after the answer")
	}
	kind, picture := post("/api/screen/pictures", `{"id":"`+id+`"}`)
	if kind != "application/octet-stream" || len(picture) < 1000 {
		t.Fatal(kind, len(picture))
	}
	server.StopScreen()
	if _, reply := post("/api/screen/pictures", `{"id":"`+id+`"}`); !strings.Contains(reply, "stopped") {
		t.Fatal(reply)
	}
}

func TestScreenCaptureSpeed(t *testing.T) {
	source, _ := openWindowsScreen()
	defer source.Close()
	if shot, _ := source.Capture(0, 0); shot.Blocked {
		t.Skip("no screen here")
	}
	started := time.Now()
	for range 20 {
		source.Capture(0, 0)
	}
	t.Log("one capture takes", time.Since(started)/20)
}

var (
	originalBar uintptr
	growingBar  = windows.NewCallback(func(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
		if message == win.WM_APP+9 {
			return uintptr(useStack(200))
		}
		return win.CallWindowProc(originalBar, hwnd, message, wParam, lParam)
	})
)

//go:noinline
func useStack(depth int) byte {
	var pad [1024]byte
	if depth == 0 {
		return pad[0]
	}
	pad[depth%1024] = byte(depth)
	return pad[depth*7%1024] + useStack(depth-1)
}

// Windows writes the next message while it calls back into Go. When that call
// needs a larger stack, Go moves the stack. The bar once missed the message
// that closes it because of that, and stayed on the screen.
func TestScreenBarClosesAfterItsStackMoved(t *testing.T) {
	if len(windowsScreens()) == 0 {
		t.Skip("no screen here")
	}
	for range 3 {
		bar := screenBar(false, receiver.ScreenView{Device: receiver.Device{Label: "Pixel 9"}, Since: time.Now()}, func() {})
		bar.open()
		handle := func() win.HWND { bar.mu.Lock(); defer bar.mu.Unlock(); return bar.hwnd }
		reached := func(done func() bool) bool {
			for end := time.Now().Add(3 * time.Second); !done(); time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					return false
				}
			}
			return true
		}
		if !reached(func() bool { return handle() != 0 }) {
			t.Skip("the bar did not open")
		}
		time.Sleep(100 * time.Millisecond)
		window := handle()
		originalBar = win.SetWindowLongPtr(window, win.GWLP_WNDPROC, growingBar)
		win.SendMessage(window, win.WM_APP+9, 0, 0)
		bar.close()
		if !reached(func() bool { return handle() == 0 }) {
			t.Fatal("the bar stayed")
		}
	}
}
