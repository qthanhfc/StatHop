package receiver

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"

	"syncvoice/internal/screenview"
)

// testScreen stands in for Windows.
type testScreen struct {
	mu       sync.Mutex
	settings ScreenSettings
	shot     ScreenShot
	asked    []ScreenRequest
	removed  []string
	events   []ScreenEvent
	released int
	closed   int
	viewing  *ScreenView
	captures int
	work     time.Duration // of one capture
}

func newTestScreen() *testScreen {
	pix := bytes.Repeat([]byte{200, 100, 50, 0}, 320*200)
	return &testScreen{settings: ScreenSettings{Enabled: true}, shot: ScreenShot{
		Shot: screenview.Shot{Pix: pix, Width: 320, Height: 200}, Screens: 2, CursorX: 10, CursorY: 20}}
}

func (t *testScreen) with(change func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change()
}

func (t *testScreen) Capture(screen, _ int) (ScreenShot, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.captures++
	time.Sleep(t.work)
	shot := t.shot
	shot.Pix = bytes.Clone(shot.Pix)
	shot.Screen = min(screen, shot.Screens-1)
	return shot, nil
}

func (t *testScreen) Close() { t.with(func() { t.closed++ }) }

func (t *testScreen) options() ScreenOptions {
	return ScreenOptions{
		Settings: func() (settings ScreenSettings) { t.with(func() { settings = t.settings }); return },
		Open:     func() (ScreenSource, error) { return t, nil },
		Input: func(_ int, events []ScreenEvent) Delivery {
			t.with(func() { t.events = append(t.events, events...) })
			return Sent
		},
		Release: func() { t.with(func() { t.released++ }) },
		Ask:     func(_ *Server, request ScreenRequest) { t.with(func() { t.asked = append(t.asked, request) }) },
		Asked:   func(id string) { t.with(func() { t.removed = append(t.removed, id) }) },
		Changed: func(view *ScreenView) { t.with(func() { t.viewing = view }) },
	}
}

// screenPhoneTest does what screen.js does in the browser.
type screenPhoneTest struct {
	t       *testing.T
	s       *Server
	token   string
	id      string
	public  string
	private *[32]byte
	signer  ed25519.PrivateKey
	key     [32]byte
	after   uint64
	screen  int
	next    uint64
}

func (p *screenPhoneTest) start() screenReply {
	p.t.Helper()
	response := p.request("start", p.startBody())
	assertStatus(p.t, response, http.StatusOK)
	return p.accept(response)
}

func (p *screenPhoneTest) startBody() string {
	public, private, _ := box.GenerateKey(rand.Reader)
	p.private, p.public = private, base64.RawURLEncoding.EncodeToString(public[:])
	p.id = base64.RawURLEncoding.EncodeToString([]byte(rand.Text())[:16])
	p.after, p.next = 0, 1
	signature := ""
	if p.signer != nil {
		signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(p.signer, []byte(screenContext+p.id+"\n"+p.public)))
	}
	return fmt.Sprintf(`{"id":%q,"key":%q,"signature":%q}`, p.id, p.public, signature)
}

// resumeBody asks to continue the current view after a lost connection.
func (p *screenPhoneTest) resumeBody() string {
	id, key := p.id, p.key
	body := p.startBody()
	proof := sha512.Sum512(append(key[:], screenContinues+p.id+"\n"+p.public...))
	return strings.TrimSuffix(body, "}") + fmt.Sprintf(`,"resume":%q,"proof":%q}`, id, base64.RawURLEncoding.EncodeToString(proof[:]))
}

func (p *screenPhoneTest) accept(response *httptest.ResponseRecorder) screenReply {
	p.t.Helper()
	reply := decodeJSON[screenReply](p.t, response)
	peer, ok := decodeKey(reply.Key, 32)
	if !ok {
		p.t.Fatal("no key", reply)
	}
	box.Precompute(&p.key, (*[32]byte)(peer), p.private)
	return reply
}

func (p *screenPhoneTest) request(path, body string) *httptest.ResponseRecorder {
	return request(p.s, "POST", "/api/screen/"+path, p.token, body)
}

func (p *screenPhoneTest) poll() (screenHeader, [][]byte, string) {
	p.t.Helper()
	response := p.request("pictures", fmt.Sprintf(`{"id":%q,"after":%d,"screen":%d}`, p.id, p.after, p.screen))
	if response.Header().Get("Content-Type") != "application/octet-stream" {
		return screenHeader{}, nil, decodeJSON[screenReply](p.t, response).Result
	}
	body := response.Body.Bytes()
	number := binary.BigEndian.Uint64(body)
	message, ok := secretbox.Open(nil, body[8:], screenNonce(screenFromPC, number), &p.key)
	if !ok || number <= p.after {
		p.t.Fatal("the update cannot be opened", number)
	}
	size := binary.BigEndian.Uint32(message)
	var header screenHeader
	if err := json.Unmarshal(message[4:4+size], &header); err != nil || header.Number != number {
		p.t.Fatal(err, header)
	}
	p.after, p.screen = number, header.Screen
	var pictures [][]byte
	rest := message[4+size:]
	for _, patch := range header.Patches {
		pictures, rest = append(pictures, rest[:patch[4]]), rest[patch[4]:]
	}
	if len(rest) != 0 {
		p.t.Fatal(len(rest), "bytes left")
	}
	return header, pictures, ""
}

func (p *screenPhoneTest) seal(sequence uint64, events string) string {
	sealed := secretbox.Seal(nil, []byte(events), screenNonce(screenFromPhone, sequence), &p.key)
	return fmt.Sprintf(`{"id":%q,"sequence":%d,"box":%q}`, p.id, sequence, base64.StdEncoding.EncodeToString(sealed))
}

func (p *screenPhoneTest) input(events string) screenReply {
	p.t.Helper()
	response := p.request("input", p.seal(p.next, events))
	reply := decodeJSON[screenReply](p.t, response)
	if response.Code == http.StatusOK {
		p.next = reply.Next
	}
	return reply
}

func screenTestServer(t *testing.T) (*Server, *testScreen, *screenPhoneTest) {
	t.Helper()
	s := newServer(testAddress, "PC", func(string) Delivery { return Sent }, nil)
	windows := newTestScreen()
	s.options.Trackpad = TrackpadOptions{Apply: func([]TrackpadEvent) Delivery { return Sent }, Release: func() {}}
	s.options.Screen = windows.options()
	t.Cleanup(s.Close)
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	return s, windows, &screenPhoneTest{t: t, s: s, token: phoneToken}
}

func openTestScreen(t *testing.T, s *Server, phone *screenPhoneTest, answer ScreenAnswer) {
	t.Helper()
	if reply := phone.start(); reply.Result != "pending" || reply.WaitMS <= 0 {
		t.Fatal(reply)
	}
	if err := s.AnswerScreen(phone.id, answer); err != nil {
		t.Fatal(err)
	}
	if _, _, result := phone.poll(); result != "" {
		t.Fatal(result)
	}
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

func TestScreenNeedsTheSwitchTheRightsAndAnAnswerOnThePC(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	offered := func() any {
		return decodeJSON[map[string]any](t, request(s, "GET", "/api/session", phoneToken, ""))["screen"]
	}
	windows.with(func() { windows.settings.Enabled = false })
	if offered() != "off" {
		t.Fatal(offered())
	}
	response := phone.request("start", phone.startBody())
	assertStatus(t, response, http.StatusForbidden)
	windows.with(func() { windows.settings.Enabled = true })
	if offered() != "on" {
		t.Fatal(offered())
	}

	reply := phone.start()
	if reply.Result != "pending" || len(windows.asked) != 1 || windows.asked[0].ID != phone.id || windows.asked[0].CanTrust || !windows.asked[0].CanControl {
		t.Fatal(reply, windows.asked)
	}
	// The phone waits for the answer and gets no picture before it.
	go func() {
		time.Sleep(30 * time.Millisecond)
		s.AnswerScreen(phone.id, ScreenAnswer{Allow: true, Control: true})
	}()
	response = phone.request("pictures", fmt.Sprintf(`{"id":%q}`, phone.id))
	if answer := decodeJSON[screenReply](t, response); answer.Result != "active" || !answer.Control {
		t.Fatal(answer)
	}
	// The same question after the answer still gets the answer, not a picture.
	response = phone.request("pictures", fmt.Sprintf(`{"id":%q,"wait":true}`, phone.id))
	if answer := decodeJSON[screenReply](t, response); answer.Result != "active" || !answer.Control {
		t.Fatal(answer)
	}
	if view, watching := s.ScreenViewing(); !watching || !view.Control || windows.viewing == nil || !s.RemoteControlActive() {
		t.Fatal(view, watching)
	}
	header, pictures, _ := phone.poll()
	if header.Width != 320 || header.Height != 200 || header.Screens != 2 || len(pictures) == 0 || fmt.Sprint(header.Cursor) != "[10 20]" {
		t.Fatal(header)
	}
	picture, err := jpeg.Decode(bytes.NewReader(pictures[0]))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, b, _ := picture.At(5, 5).RGBA(); r>>8 < 40 || r>>8 > 60 || b>>8 < 190 {
		t.Fatal("wrong colors", r>>8, b>>8)
	}

	// Losing the pointer right ends the view and the offer.
	device := s.Devices()[0].ID
	if err := s.SetDeviceAccess(device, FullAccess&^UsePointer); err != nil {
		t.Fatal(err)
	}
	if _, watching := s.ScreenViewing(); watching || offered() != nil {
		t.Fatal("still watching", offered())
	}
	eventually(t, "the capture was not closed", func() bool { windows.mu.Lock(); defer windows.mu.Unlock(); return windows.closed == 1 })
	assertStatus(t, phone.request("start", phone.startBody()), http.StatusForbidden)
}

func TestScreenRefusalsReachThePhone(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	phone.start()
	if err := s.AnswerScreen(phone.id, ScreenAnswer{}); err != nil {
		t.Fatal(err)
	}
	if _, _, result := phone.poll(); result != screenDenied || windows.closed != 0 {
		t.Fatal(result)
	}
	if s.AnswerScreen(phone.id, ScreenAnswer{Allow: true}) == nil {
		t.Fatal("a refused request was opened later")
	}
	// Nobody answers in time.
	phone.start()
	s.screen.mu.Lock()
	s.screen.view.expires = time.Now()
	s.armScreenLocked(s.screen.view)
	s.screen.mu.Unlock()
	if _, _, result := phone.poll(); result != screenExpired {
		t.Fatal(result)
	}
	if len(windows.removed) != 2 {
		t.Fatal("the questions stayed on the PC", windows.removed)
	}
	// The phone gives up while the question is open.
	phone.start()
	assertStatus(t, phone.request("stop", fmt.Sprintf(`{"id":%q}`, phone.id)), http.StatusOK)
	if s.AnswerScreen(phone.id, ScreenAnswer{Allow: true}) == nil {
		t.Fatal("a cancelled request was opened")
	}
}

func TestScreenTrafficIsUselessWithoutTheKeys(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	windows.with(func() { windows.shot.CursorX++ })
	response := phone.request("pictures", fmt.Sprintf(`{"id":%q,"after":%d}`, phone.id, phone.after))
	if body := response.Body.Bytes(); bytes.Contains(body, []byte("cursor")) || bytes.Contains(body, []byte("JFIF")) {
		t.Fatal("the update is readable")
	}
	// The session token alone, as heard on the network, cannot click.
	stranger := &screenPhoneTest{t: t, s: s, token: phoneToken, id: phone.id}
	rand.Read(stranger.key[:])
	assertStatus(t, stranger.request("input", stranger.seal(1, `[{"kind":"click","button":"left"}]`)), http.StatusBadRequest)
	// A recorded request does not act again, and does not end the view.
	click := phone.seal(1, `[{"kind":"click","button":"left"}]`)
	for range 3 {
		assertStatus(t, phone.request("input", click), http.StatusOK)
	}
	if len(windows.events) != 1 {
		t.Fatal(windows.events)
	}
	// A number may not be used for different input.
	assertStatus(t, phone.request("input", phone.seal(1, `[{"kind":"click","button":"right"}]`)), http.StatusConflict)
	if len(windows.events) != 1 {
		t.Fatal(windows.events)
	}
}

func TestRememberedPhonesSignTheRequestAndCanBeTrusted(t *testing.T) {
	s, store, _ := fullServer(t)
	windows := newTestScreen()
	s.options.Screen = windows.options()
	public, signer, _ := ed25519.GenerateKey(rand.Reader)
	key := base64.RawURLEncoding.EncodeToString(public)
	pairWithKey(t, s, FullAccess, phoneToken, key)
	phone := &screenPhoneTest{t: t, s: s, token: phoneToken}
	for _, wrong := range []bool{false, true} {
		if wrong {
			_, phone.signer, _ = ed25519.GenerateKey(rand.Reader)
		}
		response := phone.request("start", phone.startBody())
		assertStatus(t, response, http.StatusForbidden)
		if !strings.Contains(response.Body.String(), "invalid_proof") || len(windows.asked) != 0 {
			t.Fatal(response.Body.String())
		}
	}
	phone.signer = signer
	// A signature covers one key only.
	body := strings.Replace(phone.startBody(), phone.public, base64.RawURLEncoding.EncodeToString(make([]byte, 32)), 1)
	assertStatus(t, phone.request("start", body), http.StatusForbidden)

	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Trust: true})
	if !windows.asked[0].CanTrust {
		t.Fatal(windows.asked)
	}
	s.StopScreen()
	if _, _, result := phone.poll(); result != screenStopped {
		t.Fatal(result)
	}
	// The next view opens by itself, with the rights that were chosen.
	if reply := phone.start(); reply.Result != "active" || reply.Control || len(windows.asked) != 1 {
		t.Fatal(reply)
	}
	if reply := phone.input(`[{"kind":"click","button":"left"}]`); reply.Result != "view_only" || len(windows.events) != 0 {
		t.Fatal(reply)
	}
	// The phone lay locked for a while and comes back by itself. It goes on only
	// while its last touch is not too long ago.
	windows.with(func() { windows.settings.Idle = 5 * time.Minute })
	away := func(since time.Duration) *httptest.ResponseRecorder {
		t.Helper()
		s.StopScreen()
		phone.start()
		phone.poll()
		s.screen.mu.Lock()
		s.screen.view.expires = time.Now()
		s.armScreenLocked(s.screen.view)
		s.screen.grant.until, s.screen.grant.lastTouch = time.Now(), time.Now().Add(-since)
		s.screen.mu.Unlock()
		return phone.request("start", phone.resumeBody())
	}
	if response := away(6 * time.Minute); response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"idle"`) {
		t.Fatal(response.Code, response.Body.String())
	}
	if _, watching := s.ScreenViewing(); watching {
		t.Fatal("the picture came back without a touch")
	}
	if response := away(4 * time.Minute); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"active"`) {
		t.Fatal(response.Code, response.Body.String())
	}
	s.screen.mu.Lock()
	if time.Since(s.screen.view.lastTouch) < 4*time.Minute {
		t.Error("opening the phone counts as a touch")
	}
	s.screen.mu.Unlock()
	windows.with(func() { windows.settings.Idle = 0 })
	if response := away(5 * time.Hour); response.Code != http.StatusOK {
		t.Fatal("stopped although the PC chose to never stop")
	}
	s.StopScreen()
	windows.with(func() { windows.settings.AlwaysAsk = true })
	if reply := phone.start(); reply.Result != "pending" || windows.asked[1].CanTrust {
		t.Fatal(reply)
	}
	s.StopScreen()
	windows.with(func() { windows.settings.AlwaysAsk = false })
	if err := store.ForgetScreenTrust(); err != nil {
		t.Fatal(err)
	}
	if reply := phone.start(); reply.Result != "pending" {
		t.Fatal(reply)
	}
	s.StopScreen()
	// Pairing again without the pointer also ends the trust.
	store.trustScreen(key, true, true)
	if reopened, err := openRememberedPhones(store.path); err != nil || reopened.Phones()[0].Screen != "control" {
		t.Fatal(err)
	}
	store.remember(key, "", "", FilesOnly, time.Hour)
	if trusted, _ := store.screenTrust(key); trusted {
		t.Fatal("a files-only phone is trusted with the screen")
	}
}

func TestScreenSendsOnlyWhatChanged(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	windows.with(func() { windows.shot.Pix[(100*320+200)*4] = 0 })
	header, pictures, _ := phone.poll()
	if len(pictures) != 1 || header.Patches[0] != [5]int{192, 64, 64, 64, len(pictures[0])} {
		t.Fatal(header)
	}
	// A moved pointer needs no picture.
	windows.with(func() { windows.shot.CursorX = 50 })
	if header, pictures, _ = phone.poll(); len(pictures) != 0 || header.Cursor[0] != 50 {
		t.Fatal(header)
	}
	// After a lost update the phone gets the whole screen again.
	phone.after--
	before := phone.after
	if header, pictures, _ = phone.poll(); header.Patches[0][2] != 320 || header.Number <= before+1 {
		t.Fatal(header)
	}
	// The same for the other screen.
	phone.screen = 1
	if header, _, _ = phone.poll(); header.Screen != 1 || len(header.Patches) == 0 {
		t.Fatal(header)
	}
	phone.screen = 9
	if header, _, _ = phone.poll(); header.Screen != 1 {
		t.Fatal(header)
	}
	// Windows hides its lock screen; the phone gets no old picture.
	windows.with(func() { windows.shot.Blocked = true })
	if header, pictures, _ = phone.poll(); !header.Blocked || len(pictures) != 0 {
		t.Fatal(header)
	}
	windows.with(func() { windows.shot.Blocked = false })
	if header, pictures, _ = phone.poll(); header.Blocked || header.Patches[0][2] != 320 {
		t.Fatal(header)
	}
}

func TestScreenInputIsCheckedAndFollowsTheRights(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	good := `[{"kind":"click","at":true,"x":65535,"y":0,"button":"left"},{"kind":"scroll","dy":-240},{"kind":"key","key":"c","mods":["ctrl"]},{"kind":"text","text":"Xin chào 👋"},{"kind":"touch"}]`
	if reply := phone.input(good); reply.Result != string(Sent) || len(windows.events) != 4 {
		t.Fatal(reply, windows.events)
	}
	for _, bad := range []string{
		`[]`, `{}`, `[{"kind":"run"}]`, `[{"kind":"click","button":"middle"}]`, `[{"kind":"point","x":5,"y":5}]`,
		`[{"kind":"point","at":true,"x":65536}]`, `[{"kind":"point","at":true,"y":-1}]`, `[{"kind":"move","dx":5000}]`,
		`[{"kind":"key","key":"f25"}]`, `[{"kind":"key","key":"c","mods":["ctrl","ctrl"]}]`, `[{"kind":"key","key":"c","mods":["fn"]}]`,
		`[{"kind":"text","text":""}]`, `[{"kind":"text","text":"a\nb"}]`, `[{"kind":"text","text":"a","key":"c"}]`,
		`[{"kind":"text","text":"` + strings.Repeat("a", 201) + `"}]`, `[{"kind":"touch","x":4}]`, `[{"kind":"click","button":"left","extra":1}]`,
		`[{"kind":"click","button":"left"}] []`, `[` + strings.Repeat(`{"kind":"touch"},`, 24) + `{"kind":"touch"}]`,
	} {
		assertStatus(t, phone.request("input", phone.seal(phone.next, bad)), http.StatusBadRequest)
	}
	device := s.Devices()[0].ID
	if err := s.SetDeviceAccess(device, FullAccess&^UseInput); err != nil {
		t.Fatal(err)
	}
	if reply := phone.input(`[{"kind":"text","text":"a"}]`); reply.Result != "permission_denied" {
		t.Fatal(reply)
	}
	if reply := phone.input(`[{"kind":"point","at":true,"x":5}]`); reply.Result != string(Sent) || len(windows.events) != 5 {
		t.Fatal(reply)
	}
}

func TestScreenEndsWhenNobodyIsThere(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	windows.with(func() { windows.settings.Idle = time.Minute })
	expire := func(change func(*screenView)) {
		s.screen.mu.Lock()
		defer s.screen.mu.Unlock()
		change(s.screen.view)
		s.armScreenLocked(s.screen.view)
	}
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true})
	// Looking alone does not count, touching does, also without control.
	expire(func(view *screenView) { view.lastTouch = time.Now().Add(-50 * time.Second) })
	if reply := phone.input(`[{"kind":"touch"}]`); reply.Result != string(Sent) {
		t.Fatal(reply)
	}
	expire(func(view *screenView) {
		if time.Since(view.lastTouch) > time.Second {
			t.Error("the touch was not noticed")
		}
		view.lastTouch = time.Now().Add(-time.Minute)
	})
	if _, _, result := phone.poll(); result != screenIdle || windows.released != 1 || windows.viewing != nil {
		t.Fatal(result)
	}
	windows.with(func() { windows.settings.Idle = 0 })
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true})
	expire(func(view *screenView) { view.lastTouch = time.Now().Add(-5 * time.Hour) })
	if _, watching := s.ScreenViewing(); !watching {
		t.Fatal("ended although the PC chose to never stop")
	}
	expire(func(view *screenView) { view.expires = time.Now() })
	if _, _, result := phone.poll(); result != screenGone {
		t.Fatal(result)
	}
	// Changes on the PC apply at once.
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	windows.with(func() { windows.settings.ViewOnly = true })
	s.ApplyScreenSettings()
	if _, _, result := phone.poll(); result != screenStopped {
		t.Fatal(result)
	}
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	if view, _ := s.ScreenViewing(); view.Control {
		t.Fatal("control although the PC allows viewing only")
	}
	if err := s.SetRemoteControlPaused(s.Devices()[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if _, watching := s.ScreenViewing(); watching {
		t.Fatal("the stop button left the view open")
	}
}

func TestOnePhoneWatchesAtATime(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true})
	other := &screenPhoneTest{t: t, s: s, token: strings.Repeat("r", 32)}
	assertStatus(t, pairRequest(s, qrCode(t, s), other.token), http.StatusOK)
	assertStatus(t, other.request("start", other.startBody()), http.StatusConflict)
	other.id = phone.id
	if _, _, result := other.poll(); result != "inactive" {
		t.Fatal(result)
	}
	// The same phone may start again, for example after a reload.
	first := phone.id
	phone.start()
	if len(windows.asked) != 2 || phone.id == first {
		t.Fatal(windows.asked)
	}
	s.Disconnect(windows.asked[0].Device.ID)
	if reply := other.start(); reply.Result != "pending" {
		t.Fatal(reply)
	}
}

func TestScreenStopsDuringAWaitingRequest(t *testing.T) {
	s, _, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true})
	go func() {
		time.Sleep(50 * time.Millisecond)
		s.StopScreen()
	}()
	started := time.Now()
	if _, _, result := phone.poll(); result != screenStopped || time.Since(started) > 2*time.Second {
		t.Fatal(result, time.Since(started))
	}
}

func TestAViewContinuesAfterALostConnection(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	lose := func() {
		s.screen.mu.Lock()
		defer s.screen.mu.Unlock()
		s.screen.view.expires = time.Now()
		s.armScreenLocked(s.screen.view)
	}
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	touched := time.Now().Add(-time.Minute)
	s.screen.mu.Lock()
	s.screen.view.lastTouch = touched
	s.screen.mu.Unlock()

	// The PC noticed first, then the phone, then an answer got lost.
	lose()
	if _, watching := s.ScreenViewing(); watching {
		t.Fatal("still watching")
	}
	body := phone.resumeBody()
	phone.request("start", body)
	lose()
	if reply := phone.accept(phone.request("start", body)); reply.Result != "active" || !reply.Control {
		t.Fatal(reply)
	}
	s.screen.mu.Lock()
	if !s.screen.view.lastTouch.Equal(touched) {
		t.Error("a lost connection counts as a touch")
	}
	s.screen.mu.Unlock()
	if header, _, result := phone.poll(); result != "" || header.Width != 320 {
		t.Fatal(result)
	}
	if reply := phone.accept(phone.request("start", phone.resumeBody())); reply.Result != "active" {
		t.Fatal(reply)
	}
	if reply := phone.input(`[{"kind":"click","button":"left"}]`); reply.Result != string(Sent) || len(windows.asked) != 1 {
		t.Fatal(reply, windows.asked)
	}
	phone.poll()

	// The session token alone, as heard on the network, does not continue it.
	stranger := *phone
	rand.Read(stranger.key[:])
	assertStatus(t, stranger.request("start", stranger.resumeBody()), http.StatusForbidden)
	if view, watching := s.ScreenViewing(); !watching || view.ID != phone.id {
		t.Fatal("a wrong proof ended the view")
	}
	other := &screenPhoneTest{t: t, s: s, token: strings.Repeat("r", 32), id: phone.id, key: phone.key}
	assertStatus(t, pairRequest(s, qrCode(t, s), other.token), http.StatusOK)
	assertStatus(t, other.request("start", other.resumeBody()), http.StatusConflict)

	refused := func(what string) {
		t.Helper()
		copied := *phone
		response := copied.request("start", copied.resumeBody())
		if response.Code == http.StatusOK || len(windows.asked) != 1 {
			t.Fatal(what, response.Body.String(), len(windows.asked))
		}
	}
	reopen := func() {
		t.Helper()
		windows.with(func() { windows.asked = nil })
		openTestScreen(t, s, phone, ScreenAnswer{Allow: true, Control: true})
	}
	// Too late. The PC is not asked either.
	lose()
	s.screen.mu.Lock()
	s.screen.grant.until = time.Now()
	s.screen.mu.Unlock()
	refused("too late")
	reopen()
	s.StopScreen()
	refused("stopped on the PC")
	reopen()
	lose()
	s.StopScreen()
	refused("stopped while the phone was away")
	reopen()
	lose()
	windows.with(func() { windows.settings.Enabled = false })
	s.ApplyScreenSettings()
	windows.with(func() { windows.settings.Enabled = true })
	refused("switched off")
	reopen()
	assertStatus(t, phone.request("stop", fmt.Sprintf(`{"id":%q}`, phone.id)), http.StatusOK)
	refused("stopped on the phone")
	// The rights of today count, not those of the earlier view.
	reopen()
	lose()
	windows.with(func() { windows.settings.ViewOnly = true })
	if reply := phone.accept(phone.request("start", phone.resumeBody())); reply.Result != "active" || reply.Control {
		t.Fatal(reply)
	}
	phone.poll()
	lose()
	if err := s.SetDeviceAccess(s.Devices()[0].ID, FullAccess&^UsePointer); err != nil {
		t.Fatal(err)
	}
	if s.screen.grant != nil {
		t.Fatal("the grant survived the lost right")
	}
}

func TestScreenDetailFollowsTheMeasuredSpeed(t *testing.T) {
	var speed screenSpeed
	send := func(perSecond, times int) {
		for range times {
			speed.add(200<<10, 200*1000/perSecond) // in KB
		}
	}
	send(200000, 5)
	speed.add(10<<10, 5000) // The radio slept before a small update.
	if speed.level != 0 {
		t.Fatal(speed)
	}
	send(700, 7)
	if speed.level != 1 {
		t.Fatal(speed)
	}
	send(1400, 20) // Better, but not enough to change back.
	if speed.level != 1 {
		t.Fatal(speed)
	}
	send(200, 20)
	if speed.level != 2 {
		t.Fatal(speed)
	}
	send(5000, 2) // One fast moment is not enough.
	if speed.level != 2 {
		t.Fatal(speed)
	}
	send(5000, 20)
	if speed.level != 0 {
		t.Fatal(speed)
	}

	s, _, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true})
	view := s.screen.view
	for range 4 {
		view.sent = 200 << 10
		assertStatus(t, phone.request("pictures", fmt.Sprintf(`{"id":%q,"after":%d,"screen":7,"took":2000}`, phone.id, view.number)), http.StatusOK)
	}
	if view.width != screenNarrow {
		t.Fatal(view.width, view.speed)
	}
}

func TestTheNextPictureIsMadeWhileThePhoneReceives(t *testing.T) {
	s, windows, phone := screenTestServer(t)
	openTestScreen(t, s, phone, ScreenAnswer{Allow: true})
	view := s.screen.view
	change := func() { windows.with(func() { windows.shot.Pix[0]++ }) }
	made := func() bool {
		view.frames.Lock()
		defer view.frames.Unlock()
		return view.next != nil
	}
	eventually(t, "nothing was prepared after the first picture", made)
	// It had no change, so the phone gets the change that came later.
	change()
	if header, _, _ := phone.poll(); len(header.Patches) != 1 {
		t.Fatal(header)
	}
	change()
	eventually(t, "nothing was prepared", made)
	windows.with(func() { windows.work = 200 * time.Millisecond })
	started := time.Now()
	if header, _, _ := phone.poll(); len(header.Patches) != 1 || time.Since(started) > 100*time.Millisecond {
		t.Fatal(header, time.Since(started))
	}
	windows.with(func() { windows.work = 0 })
	// A prepared change is useless after a lost update: the phone gets everything.
	change()
	eventually(t, "nothing was prepared", made)
	phone.after--
	if header, _, _ := phone.poll(); header.Patches[0][2] != 320 {
		t.Fatal(header)
	}
	// Preparing never touches a closed capture, and stops with the view.
	s.StopScreen()
	eventually(t, "not closed", func() (closed bool) { windows.with(func() { closed = windows.closed == 1 }); return })
	before := 0
	windows.with(func() { before = windows.captures })
	s.prepareScreen(view)
	windows.with(func() {
		if windows.captures != before {
			t.Error("captured after the end")
		}
	})
	if view.stats.moving == 0 || view.stats.movingTime <= 0 {
		t.Error("the pace was not measured", view.stats)
	}
}
