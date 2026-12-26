package receiver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"

	"syncvoice/internal/screenview"
)

// Viewing the PC screen from a phone. The phone asks for one update at a time,
// so a slow network lowers the frame rate instead of adding delay.
//
// The default connection uses plain HTTP. Pictures and input are therefore
// encrypted with a key that both sides agree on for each view, and a
// remembered phone signs its request. Someone who only listens on the network
// can neither watch nor type, even with the session token.
const (
	screenAskTime   = 30 * time.Second
	screenWait      = 8 * time.Second
	screenAbsence   = 6 * time.Second
	screenHold      = 5 * time.Second
	screenResume    = 2 * time.Minute
	screenMinGap    = 33 * time.Millisecond
	screenBreath    = 5 * time.Millisecond
	screenQuietGap  = 100 * time.Millisecond
	screenContext   = "StatHop screen view v1\n"
	screenContinues = "StatHop screen resume v1\n"
	screenMaxEvents = 24
	screenMaxText   = 200
	screenFromPhone = 1
	screenFromPC    = 2
	screenPosition  = 65535
)

// Reasons why a view ends, as sent to the phone.
const (
	screenDenied   = "denied"
	screenExpired  = "expired"
	screenStopped  = "stopped"
	screenIdle     = "idle"
	screenGone     = "gone"
	screenOff      = "off"
	screenFailed   = "failed"
	screenReplaced = "replaced"
)

// ScreenSettings are chosen on the PC.
type ScreenSettings struct {
	Enabled bool
	// ViewOnly refuses taps and keys from every phone.
	ViewOnly bool
	// AlwaysAsk also asks for phones that were trusted before.
	AlwaysAsk bool
	// Idle ends a view that long after the last touch. Zero never does.
	Idle time.Duration
	// Detail limits the picture width. Zero adapts it to the connection.
	Detail int
}

// ScreenRequest describes a phone that asks to see the screen.
type ScreenRequest struct {
	ID         string
	Device     Device
	CanControl bool
	CanTrust   bool
	Expires    time.Time
}

type ScreenAnswer struct{ Allow, Control, Trust bool }

// ScreenView describes the phone that is watching now.
type ScreenView struct {
	ID      string
	Device  Device
	Control bool
	Since   time.Time
}

type ScreenShot struct {
	screenview.Shot
	Screen, Screens int
	// Cursor is a position in the picture, or negative when it is elsewhere.
	CursorX, CursorY int
	// Blocked means that Windows shows its lock screen or an administrator prompt.
	Blocked bool
	// The size of the screen itself and the time to make the picture smaller.
	FullWidth, FullHeight int
	Scaling               time.Duration
	// Method names how the picture was taken, for the log.
	Method string
}

// ScreenSource captures the screen for one view. Its picture stays valid until
// the next call.
type ScreenSource interface {
	Capture(screen, maxWidth int) (ScreenShot, error)
	Close()
}

// ScreenEvent is a touch or key from a phone. Positions run from 0 to 65535
// across the shown screen.
type ScreenEvent struct {
	Kind   string   `json:"kind"`
	At     bool     `json:"at,omitempty"`
	X      int      `json:"x,omitempty"`
	Y      int      `json:"y,omitempty"`
	DX     int32    `json:"dx,omitempty"`
	DY     int32    `json:"dy,omitempty"`
	Button string   `json:"button,omitempty"`
	Key    string   `json:"key,omitempty"`
	Mods   []string `json:"mods,omitempty"`
	Text   string   `json:"text,omitempty"`
}

type ScreenOptions struct {
	Settings func() ScreenSettings
	Open     func() (ScreenSource, error)
	Input    func(screen int, events []ScreenEvent) Delivery
	Release  func()
	// Ask shows a question on the PC and returns at once. Asked(id) removes it.
	Ask   func(*Server, ScreenRequest)
	Asked func(id string)
	// Changed runs when a view starts or ends. It must not call the server.
	Changed func(*ScreenView)
}

func (o ScreenOptions) available() bool {
	return o.Settings != nil && o.Open != nil && o.Input != nil && o.Release != nil && o.Ask != nil && o.Asked != nil
}

type screenState struct {
	mu   sync.Mutex
	view *screenView // the current request or view
	last *screenView // the previous one, so its phone learns why it ended
	// grant lets a phone that lost the connection continue without a question.
	grant *screenGrant
}

// screenGrant remembers what the PC allowed in a view that was cut off.
type screenGrant struct {
	id        string
	phone     *phoneSession
	key       [32]byte
	control   bool
	lastTouch time.Time
	until     time.Time
}

// proves checks that the phone has the key of the earlier view. The session
// token alone can be overheard, so it does not continue a view.
func (g *screenGrant) proves(id, key, proof string) bool {
	sent, ok := decodeKey(proof, sha512.Size)
	want := sha512.Sum512(append(g.key[:], screenContinues+id+"\n"+key...))
	return ok && subtle.ConstantTimeCompare(sent, want[:]) == 1
}

func (g *screenGrant) belongs(phone *phoneSession) bool {
	return g.phone == phone || phone.rememberedKey != "" && g.phone.rememberedKey == phone.rememberedKey
}

// The caller holds mu. A view that is still open on the PC counts as cut off,
// because the phone may notice a lost connection first.
func (s *screenState) grantFor(id string, phone *phoneSession) *screenGrant {
	grant := s.grant
	if view := s.view; view != nil && view.active && view.id == id {
		grant = view.grant()
	}
	if grant == nil || grant.id != id || !grant.belongs(phone) || !time.Now().Before(grant.until) {
		return nil
	}
	return grant
}

func (v *screenView) grant() *screenGrant {
	return &screenGrant{id: v.id, phone: v.phone, key: v.key, control: v.control, lastTouch: v.lastTouch, until: time.Now().Add(screenResume)}
}

type screenView struct {
	id, clientKey string
	phone         *phoneSession
	device        Device
	key           [32]byte
	publicKey     string
	canTrust      bool

	// Guarded by screenState.mu.
	control    bool
	active     bool
	ended      string
	since      time.Time
	expires    time.Time // of the question, or of the phone's silence
	lastTouch  time.Time
	timer      *time.Timer
	holdTimer  *time.Timer
	source     ScreenSource
	changed    chan struct{}
	inputs     uint64
	inputHash  [sha256.Size]byte
	inputReply screenReply
	watched    bool // the phone has asked for a picture

	// shown is the screen in the latest picture, which taps refer to.
	shown atomic.Int64

	// frames lets one update run at a time and guards the fields below.
	frames   sync.Mutex
	encoder  screenview.Encoder
	number   uint64
	screen   int
	header   screenHeader // the previous one, to notice a moved pointer
	captured time.Time
	worked   time.Duration // on the latest capture and its encoding
	next     *screenUpdate // made while the phone still received the previous one
	width    int
	speed    screenSpeed
	sent     int // bytes in the latest update
	stats    screenStats
}

// screenUpdate is ready to be numbered and encrypted.
type screenUpdate struct {
	header  screenHeader
	patches []screenview.Patch
}

type screenStats struct {
	pictures, bytes        int
	capture, scale, encode time.Duration
	full, method           string
	// moving counts pictures that directly follow another one. Their pace shows
	// how smooth the view is, without the time in which nothing changed.
	moving     int
	movingTime time.Duration
	latest     time.Time
}

func (s *screenStats) add(now time.Time, size int) {
	s.pictures++
	s.bytes += size
	if gap := now.Sub(s.latest); gap < 400*time.Millisecond {
		s.moving++
		s.movingTime += gap
	}
	s.latest = now
}

type screenReply struct {
	Result  string `json:"result"`
	Next    uint64 `json:"next,omitempty"`
	Key     string `json:"key,omitempty"`
	Control bool   `json:"control,omitempty"`
	WaitMS  int64  `json:"waitMs,omitempty"`
}

// screenAccess says what the phone may show for this feature: "" when this PC
// or the phone's rights do not include it, "off" when it is switched off.
func (s *Server) screenAccess(phone *phoneSession) string {
	if !s.options.Screen.available() || !phone.access.Has(UsePointer) {
		return ""
	}
	if !s.options.Screen.Settings().Enabled {
		return "off"
	}
	return "on"
}

// screenPhone checks the session for a screen request. It returns with s.mu held.
func (s *Server) screenPhone(w http.ResponseWriter, r *http.Request) *phoneSession {
	s.mu.Lock()
	phone := s.sessionLocked(bearerToken(r))
	status, reply := 0, any(nil)
	switch {
	case s.closed || phone == nil:
		status, reply = http.StatusUnauthorized, errorInfo{"pair_required"}
	case s.screenAccess(phone) == "":
		status, reply = http.StatusForbidden, errorInfo{"permission_denied"}
	case s.screenAccess(phone) == "off":
		status, reply = http.StatusForbidden, screenReply{Result: screenOff}
	case phone.controlPaused:
		status, reply = http.StatusForbidden, screenReply{Result: "control_paused"}
	case !s.remoteRequestInLAN(r):
		status, reply = http.StatusForbidden, screenReply{Result: "lan_required"}
	}
	if status != 0 {
		s.mu.Unlock()
		writeJSON(w, status, reply)
		return nil
	}
	phone.lastSeen = time.Now()
	return phone
}

func decodeKey(value string, size int) ([]byte, bool) {
	data, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return data, err == nil && len(data) == size
}

func (s *Server) startScreen(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID        string `json:"id"`
		Key       string `json:"key"`
		Signature string `json:"signature,omitempty"`
		// Resume names an earlier view of this phone that lost its connection.
		Resume string `json:"resume,omitempty"`
		Proof  string `json:"proof,omitempty"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	peer, valid := decodeKey(input.Key, 32)
	if !valid || !validTrackpadID(input.ID) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	phone := s.screenPhone(w, r)
	if phone == nil {
		return
	}
	defer s.mu.Unlock()
	if phone.rememberedKey != "" {
		signer, _ := rememberedPublicKey(phone.rememberedKey)
		signature, ok := decodeKey(input.Signature, ed25519.SignatureSize)
		if !ok || !ed25519.Verify(signer, []byte(screenContext+input.ID+"\n"+input.Key), signature) {
			s.log().Warn("screen view refused", "device", phone.device.ID, "reason", "unsigned request")
			writeJSON(w, http.StatusForbidden, errorInfo{"invalid_proof"})
			return
		}
	}
	state := &s.screen
	state.mu.Lock()
	defer state.mu.Unlock()
	if view := state.view; view != nil {
		if view.phone == phone && view.id == input.ID && view.clientKey == input.Key {
			writeJSON(w, http.StatusOK, view.reply())
			return
		}
		if view.phone != phone && !(input.Resume != "" && state.grantFor(input.Resume, phone) != nil) {
			writeJSON(w, http.StatusConflict, screenReply{Result: "busy"})
			return
		}
	}
	var grant *screenGrant
	if input.Resume != "" {
		if grant = state.grantFor(input.Resume, phone); grant != nil && !grant.proves(input.ID, input.Key, input.Proof) {
			writeJSON(w, http.StatusForbidden, errorInfo{"invalid_proof"})
			return
		}
	}
	if state.view != nil {
		s.endScreenLocked(state.view, screenReplaced)
	}
	public, private, err := box.GenerateKey(rand.Reader)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, screenReply{Result: screenFailed})
		return
	}
	settings := s.options.Screen.Settings()
	view := &screenView{
		id: input.ID, clientKey: input.Key, phone: phone, device: phone.device,
		publicKey: base64.RawURLEncoding.EncodeToString(public[:]),
		canTrust:  phone.rememberedKey != "" && !settings.AlwaysAsk,
		changed:   make(chan struct{}),
	}
	box.Precompute(&view.key, (*[32]byte)(peer), private)
	state.view = view
	if grant != nil {
		s.openScreenLocked(view, grant.control)
		if view.active {
			// The answer may get lost as well, so the grant stays until the phone
			// has used this view. Waiting must not look like a touch.
			state.grant = grant
			view.lastTouch = grant.lastTouch
			s.armScreenLocked(view)
		}
		writeJSON(w, http.StatusOK, view.reply())
		return
	}
	last := state.grant
	state.grant = nil
	if last != nil && (input.Resume != last.id || !last.belongs(phone)) {
		last = nil
	}
	if last != nil && settings.Idle > 0 && !time.Now().Before(last.lastTouch.Add(settings.Idle)) {
		// The phone was put away for longer than the owner allows. It comes back
		// by itself, so opening it must not count as a touch.
		state.view = nil
		writeJSON(w, http.StatusConflict, screenReply{Result: screenIdle})
		return
	}
	if view.canTrust {
		if trusted, control := s.options.Remembered.screenTrust(phone.rememberedKey); trusted {
			s.openScreenLocked(view, control)
			if last != nil && view.active {
				view.lastTouch = last.lastTouch
				s.armScreenLocked(view)
			}
			writeJSON(w, http.StatusOK, view.reply())
			return
		}
	}
	if input.Resume != "" {
		// Do not ask on the PC only because a phone came back much later.
		state.view = nil
		writeJSON(w, http.StatusConflict, screenReply{Result: screenGone})
		return
	}
	view.expires = time.Now().Add(screenAskTime)
	s.armScreenLocked(view)
	s.log().Info("screen view requested", "device", phone.device.ID)
	s.options.Screen.Ask(s, ScreenRequest{ID: view.id, Device: view.device, CanControl: !settings.ViewOnly, CanTrust: view.canTrust, Expires: view.expires})
	writeJSON(w, http.StatusOK, view.reply())
}

func (v *screenView) reply() screenReply {
	if v.ended != "" {
		return screenReply{Result: v.ended}
	}
	if !v.active {
		return screenReply{Result: "pending", Key: v.publicKey, WaitMS: max(0, time.Until(v.expires).Milliseconds())}
	}
	return screenReply{Result: "active", Key: v.publicKey, Control: v.control, Next: v.inputs + 1}
}

// AnswerScreen applies the choice made on the PC.
func (s *Server) AnswerScreen(id string, answer ScreenAnswer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := &s.screen
	state.mu.Lock()
	defer state.mu.Unlock()
	view := state.view
	if view == nil || view.id != id || view.active || !time.Now().Before(view.expires) {
		return ErrDeviceNotFound
	}
	if !answer.Allow {
		s.endScreenLocked(view, screenDenied)
		return nil
	}
	var err error
	if answer.Trust && view.canTrust {
		// The view can start even when the choice cannot be saved.
		err = s.options.Remembered.trustScreen(view.phone.rememberedKey, true, answer.Control)
	}
	s.openScreenLocked(view, answer.Control)
	return err
}

// The caller holds s.mu and s.screen.mu.
func (s *Server) openScreenLocked(view *screenView, control bool) {
	source, err := s.options.Screen.Open()
	if err != nil {
		s.log().Error("screen not captured", "error", err)
		s.endScreenLocked(view, screenFailed)
		return
	}
	now := time.Now()
	view.source, view.active = source, true
	view.control = control && !s.options.Screen.Settings().ViewOnly
	view.since, view.lastTouch, view.expires = now, now, now.Add(screenAbsence)
	s.options.Screen.Asked(view.id)
	close(view.changed)
	view.changed = make(chan struct{})
	// The trackpad of another phone would fight with the taps on the picture.
	s.releaseTrackpad(nil)
	s.armScreenLocked(view)
	s.log().Info("screen view started", "device", view.device.ID, "control", view.control)
	if s.options.Screen.Changed != nil {
		s.options.Screen.Changed(&ScreenView{ID: view.id, Device: view.device, Control: view.control, Since: now})
	}
}

// The caller holds s.screen.mu.
func (s *Server) endScreenLocked(view *screenView, reason string) {
	if view.ended != "" {
		return
	}
	view.ended = reason
	if view.timer != nil {
		view.timer.Stop()
	}
	if view.holdTimer != nil {
		view.holdTimer.Stop()
	}
	if s.screen.view == view {
		s.screen.view = nil
	}
	s.screen.last = view
	close(view.changed)
	s.options.Screen.Asked(view.id)
	if !view.active {
		s.log().Info("screen view not started", "device", view.device.ID, "reason", reason)
		return
	}
	switch {
	case reason != screenGone:
		// Somebody ended it on purpose, or this phone already continues.
		s.screen.grant = nil
	case view.watched:
		s.screen.grant = view.grant()
	}
	s.options.Screen.Release()
	if s.options.Screen.Changed != nil {
		s.options.Screen.Changed(nil)
	}
	go func() {
		// A capture may still be running.
		view.frames.Lock()
		defer view.frames.Unlock()
		view.source.Close()
		clear(view.key[:])
		seconds := time.Since(view.since).Seconds()
		stats, pictures := view.stats, max(1, view.stats.pictures)
		s.log().Info("screen view ended", "device", view.device.ID, "reason", reason, "seconds", int(seconds),
			"pictures", stats.pictures, "movingPerSecond", int(float64(stats.moving)/max(.05, stats.movingTime.Seconds())+.5), "screen", stats.full, "method", stats.method,
			"captureMs", (stats.capture-stats.scale).Milliseconds()/int64(pictures), "scaleMs", stats.scale.Milliseconds()/int64(pictures), "encodeMs", stats.encode.Milliseconds()/int64(pictures),
			"averageKB", stats.bytes/pictures/1024, "width", view.width, "KBperSecond", int(view.speed.rate/1024))
	}()
}

// armScreenLocked ends a view when nobody answers, the phone goes silent or
// nobody touched the picture for the time chosen on the PC.
func (s *Server) armScreenLocked(view *screenView) {
	if view.timer != nil {
		view.timer.Stop()
	}
	now := time.Now()
	at, reason := view.expires, screenExpired
	if view.active {
		reason = screenGone
		if idle := s.options.Screen.Settings().Idle; idle > 0 && view.lastTouch.Add(idle).Before(at) {
			at, reason = view.lastTouch.Add(idle), screenIdle
		}
	}
	if !now.Before(at) {
		s.endScreenLocked(view, reason)
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(at.Sub(now), func() {
		s.screen.mu.Lock()
		defer s.screen.mu.Unlock()
		if view.ended == "" && view.timer == timer {
			s.armScreenLocked(view)
		}
	})
	view.timer = timer
}

// StopScreen ends the current view from the PC.
func (s *Server) StopScreen() { s.endScreen(nil, screenStopped) }

// ApplyScreenSettings ends a view that the new settings no longer allow.
func (s *Server) ApplyScreenSettings() {
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	if !s.options.Screen.Settings().Enabled {
		s.screen.grant = nil
	}
	view := s.screen.view
	if view == nil {
		return
	}
	switch settings := s.options.Screen.Settings(); {
	case !settings.Enabled:
		s.endScreenLocked(view, screenOff)
	case settings.ViewOnly && view.control:
		s.endScreenLocked(view, screenStopped)
	default:
		s.armScreenLocked(view)
	}
}

func (s *Server) endScreen(phone *phoneSession, reason string) {
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	if grant := s.screen.grant; grant != nil && (phone == nil || grant.belongs(phone)) {
		s.screen.grant = nil
	}
	if view := s.screen.view; view != nil && (phone == nil || view.phone == phone) {
		s.endScreenLocked(view, reason)
	}
}

// ScreenViewing reports the phone that is watching now.
func (s *Server) ScreenViewing() (ScreenView, bool) {
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	if view := s.screen.view; view != nil && view.active {
		return ScreenView{ID: view.id, Device: view.device, Control: view.control, Since: view.since}, true
	}
	return ScreenView{}, false
}

// ScreenAsking reports whether the request still waits for an answer.
func (s *Server) ScreenAsking(id string) bool {
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	view := s.screen.view
	return view != nil && view.id == id && !view.active
}

// findScreen returns the view of this phone, or answers why there is none.
func (s *Server) findScreen(w http.ResponseWriter, r *http.Request, id string) *screenView {
	phone := s.screenPhone(w, r)
	if phone == nil {
		return nil
	}
	defer s.mu.Unlock()
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	if view := s.screen.view; view != nil && view.phone == phone && view.id == id {
		return view
	}
	result := "inactive"
	if view := s.screen.last; view != nil && view.phone == phone && view.id == id {
		result = view.ended
	}
	writeJSON(w, http.StatusConflict, screenReply{Result: result})
	return nil
}

func (s *Server) stopScreen(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if view := s.findScreen(w, r, input.ID); view != nil {
		s.endScreen(view.phone, screenStopped)
		writeJSON(w, http.StatusOK, screenReply{Result: screenStopped})
	}
}

type screenHeader struct {
	Number  uint64   `json:"n"`
	Width   int      `json:"w,omitempty"`
	Height  int      `json:"h,omitempty"`
	Screen  int      `json:"screen"`
	Screens int      `json:"screens"`
	Blocked bool     `json:"blocked,omitempty"`
	Cursor  []int    `json:"cursor,omitempty"`
	Patches [][5]int `json:"patches,omitempty"`
}

// screenPictures answers with the next change of the screen, encrypted. While
// the question is open on the PC it answers with JSON instead.
func (s *Server) screenPictures(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID     string `json:"id"`
		After  uint64 `json:"after,omitempty"`
		Screen int    `json:"screen,omitempty"`
		// Wait asks only for the answer to the question on the PC. The answer
		// may have been given before this request arrived.
		Wait bool `json:"wait,omitempty"`
		// Took is how long the phone received the previous update, in milliseconds.
		Took int `json:"took,omitempty"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	view := s.findScreen(w, r, input.ID)
	if view == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), screenWait)
	defer cancel()
	s.screenSeen(view, true)
	defer s.screenSeen(view, false)
	s.screen.mu.Lock()
	waiting, changed := !view.active && view.ended == "", view.changed
	view.watched = view.watched || view.active && !input.Wait
	s.screen.mu.Unlock()
	if waiting || input.Wait {
		if waiting {
			select {
			case <-changed:
			case <-ctx.Done():
			}
		}
		s.screen.mu.Lock()
		reply := view.reply()
		s.screen.mu.Unlock()
		writeJSON(w, http.StatusOK, reply)
		return
	}
	view.frames.Lock()
	defer view.frames.Unlock()
	if input.After == view.number && input.After != 0 {
		view.speed.add(view.sent, input.Took)
	}
	if input.After != view.number || input.Screen != view.screen {
		// The phone missed an update or wants the other screen.
		view.encoder.Reset()
		view.screen = input.Screen
		view.next = nil
	}
	body, reason := s.nextPicture(ctx, view, input.After == 0)
	if body == nil {
		writeJSON(w, http.StatusConflict, screenReply{Result: reason})
		return
	}
	view.sent = len(body)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(body)
	if len(view.header.Patches) > 0 {
		go s.prepareScreen(view)
	}
}

// prepareScreen makes the next update while the phone receives this one, so a
// moving picture does not wait for one after the other.
func (s *Server) prepareScreen(view *screenView) {
	view.frames.Lock()
	defer view.frames.Unlock()
	if view.next != nil {
		return
	}
	s.screen.mu.Lock()
	ended, changed := view.ended != "", view.changed
	s.screen.mu.Unlock()
	if ended {
		return // The capture may be closed already.
	}
	view.rest(context.Background(), changed)
	// An error shows up again in the next request, which can report it.
	view.next, _ = s.takeScreen(view)
}

// rest keeps the pictures apart. A slow PC gets time for its own work.
func (v *screenView) rest(ctx context.Context, changed <-chan struct{}) {
	gap := max(screenMinGap, v.worked+screenBreath)
	if gap -= time.Since(v.captured); gap > 0 {
		waitScreen(ctx, changed, gap)
	}
}

// takeScreen captures the screen and finds what changed. The caller holds v.frames.
func (s *Server) takeScreen(view *screenView) (*screenUpdate, error) {
	view.captured = time.Now()
	shot, err := view.source.Capture(view.screen, view.width)
	if err != nil {
		return nil, err
	}
	captured := time.Now()
	next := &screenUpdate{header: screenHeader{Screen: shot.Screen, Screens: shot.Screens, Blocked: shot.Blocked}}
	if shot.Blocked {
		view.encoder.Reset()
	} else {
		next.header.Width, next.header.Height = shot.Width, shot.Height
		if shot.CursorX >= 0 && shot.CursorY >= 0 {
			next.header.Cursor = []int{shot.CursorX, shot.CursorY}
		}
		next.patches = view.encoder.Next(shot.Shot)
	}
	view.worked = time.Since(view.captured)
	if len(next.patches) > 0 {
		view.stats.capture += captured.Sub(view.captured)
		view.stats.scale += shot.Scaling
		view.stats.encode += time.Since(captured)
		view.stats.full = strconv.Itoa(shot.FullWidth) + "x" + strconv.Itoa(shot.FullHeight)
		view.stats.method = shot.Method
	}
	return next, nil
}

// news reports whether the phone does not know this yet.
func (u *screenUpdate) news(before screenHeader) bool {
	return len(u.patches) > 0 || !slices.Equal(u.header.Cursor, before.Cursor) || u.header.Blocked != before.Blocked || u.header.Screens != before.Screens
}

const (
	screenWide   = 1920
	screenNarrow = 1280
	screenFast   = 4000 << 10 // bytes per second, more makes no difference
	screenRough  = 40         // JPEG quality of moving pictures on a slow connection
)

// screenSpeed chooses the detail from the speed that the phone measures. The PC
// cannot measure it, because its writes only fill buffers.
type screenSpeed struct {
	rate  float64 // bytes per second
	level int     // 0 is the full detail, 2 the lowest
	votes int
}

// A level starts below the first speed and ends above the second. The gap
// keeps the picture from switching back and forth.
var screenSpeeds = [...][2]float64{{1000 << 10, 1800 << 10}, {400 << 10, 700 << 10}}

func (s *screenSpeed) add(size, milliseconds int) {
	// Small updates mostly measure how long the phone's radio slept.
	if size < 64<<10 || milliseconds < 0 {
		return
	}
	// One very fast moment must not hide the slow ones after it.
	now := min(screenFast, float64(size)*1000/float64(max(1, milliseconds)))
	if s.rate == 0 {
		s.rate = now
	}
	s.rate += .5 * (now - s.rate)
	want := s.level
	switch {
	case s.level < len(screenSpeeds) && s.rate < screenSpeeds[s.level][0]:
		want++
	case s.level > 0 && s.rate > screenSpeeds[s.level-1][1]:
		want--
	}
	if want == s.level {
		s.votes = 0
	} else if s.votes++; s.votes >= 3 {
		s.level, s.votes = want, 0
	}
}

func (s *Server) nextPicture(ctx context.Context, view *screenView, first bool) ([]byte, string) {
	view.encoder.Motion = 0
	switch detail := s.options.Screen.Settings().Detail; {
	case detail != 0:
		view.width = detail
	case view.speed.level == 0:
		view.width = screenWide
	default:
		view.width = screenNarrow
		if view.speed.level > 1 {
			view.encoder.Motion = screenRough
		}
	}
	for {
		s.screen.mu.Lock()
		ended, changed := view.ended, view.changed
		s.screen.mu.Unlock()
		if ended != "" {
			return nil, ended
		}
		next := view.next
		view.next = nil
		if next == nil {
			view.rest(ctx, changed)
			var err error
			if next, err = s.takeScreen(view); err != nil {
				s.log().Error("screen not captured", "error", err)
				s.screen.mu.Lock()
				s.endScreenLocked(view, screenFailed)
				s.screen.mu.Unlock()
				return nil, screenFailed
			}
		}
		if first || next.news(view.header) || ctx.Err() != nil {
			view.screen = next.header.Screen
			view.shown.Store(int64(next.header.Screen))
			body := view.seal(&next.header, next.patches)
			view.header = next.header
			if len(next.patches) > 0 {
				view.stats.add(time.Now(), len(body))
			}
			return body, ""
		}
		waitScreen(ctx, changed, screenQuietGap)
	}
}

// waitScreen returns early when the phone touched the picture or the view ended.
func waitScreen(ctx context.Context, changed <-chan struct{}, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-changed:
	case <-ctx.Done():
	}
	return false
}

func screenNonce(direction byte, number uint64) *[24]byte {
	var nonce [24]byte
	nonce[0] = direction
	binary.BigEndian.PutUint64(nonce[16:], number)
	return &nonce
}

// seal joins the header and the pictures and encrypts them. The number of the
// update is also its nonce, which the phone requires to grow.
func (v *screenView) seal(header *screenHeader, patches []screenview.Patch) []byte {
	v.number++
	header.Number = v.number
	size := 0
	for _, patch := range patches {
		header.Patches = append(header.Patches, [5]int{patch.Bounds.Min.X, patch.Bounds.Min.Y, patch.Bounds.Dx(), patch.Bounds.Dy(), len(patch.JPEG)})
		size += len(patch.JPEG)
	}
	encoded, _ := json.Marshal(header)
	message := make([]byte, 4, 4+len(encoded)+size)
	binary.BigEndian.PutUint32(message, uint32(len(encoded)))
	message = append(message, encoded...)
	for _, patch := range patches {
		message = append(message, patch.JPEG...)
	}
	body := make([]byte, 8, 8+len(message)+secretbox.Overhead)
	binary.BigEndian.PutUint64(body, v.number)
	return secretbox.Seal(body, message, screenNonce(screenFromPC, v.number), &v.key)
}

// screenSeen notes that the phone is there. A waiting request counts as present.
func (s *Server) screenSeen(view *screenView, waiting bool) {
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	if view.ended != "" || !view.active {
		return
	}
	view.expires = time.Now().Add(screenAbsence)
	if waiting {
		view.expires = view.expires.Add(screenWait)
	}
	s.armScreenLocked(view)
}

func validScreenEvents(events []ScreenEvent) bool {
	if len(events) == 0 || len(events) > screenMaxEvents {
		return false
	}
	for _, event := range events {
		pointing, typing := false, false
		switch event.Kind {
		case "point":
			if !event.At || event.Button != "" {
				return false
			}
			pointing = true
		case "click", "down", "up":
			if event.Button != "left" && event.Button != "right" {
				return false
			}
			pointing = true
		case "move", "scroll":
			if event.Button != "" || event.At && event.Kind == "move" ||
				event.DX < -trackpadMaxDelta || event.DX > trackpadMaxDelta || event.DY < -trackpadMaxDelta || event.DY > trackpadMaxDelta {
				return false
			}
			pointing = true
		case "key":
			if !slices.Contains(ScreenKeys, event.Key) || len(event.Mods) > 4 {
				return false
			}
			for index, mod := range event.Mods {
				if !slices.Contains(screenModifiers, mod) || slices.Contains(event.Mods[:index], mod) {
					return false
				}
			}
			typing = true
		case "text":
			if event.Text == "" || utf8.RuneCountInString(event.Text) > screenMaxText || !utf8.ValidString(event.Text) ||
				strings.ContainsFunc(event.Text, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) {
				return false
			}
			typing = true
		case "touch":
			// Someone is still looking. This keeps a view-only session open.
		default:
			return false
		}
		if !pointing && (event.At || event.X != 0 || event.Y != 0 || event.DX != 0 || event.DY != 0 || event.Button != "") ||
			!typing && (event.Key != "" || event.Mods != nil || event.Text != "") ||
			event.Kind == "key" && event.Text != "" || event.Kind == "text" && (event.Key != "" || event.Mods != nil) ||
			event.X < 0 || event.X > screenPosition || event.Y < 0 || event.Y > screenPosition {
			return false
		}
	}
	return true
}

// ScreenKeys are the keys that a phone may press. Letters and digits are for
// combinations such as Ctrl+C.
var ScreenKeys = append([]string{"esc", "tab", "enter", "backspace", "delete", "left", "right", "up", "down", "home", "end", "pageup", "pagedown", "win", "space",
	"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12"},
	strings.Split("abcdefghijklmnopqrstuvwxyz0123456789", "")...)

var screenModifiers = []string{"ctrl", "alt", "shift", "win"}

func (s *Server) screenInput(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID       string `json:"id"`
		Sequence uint64 `json:"sequence"`
		Box      string `json:"box"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	sealed, err := base64.StdEncoding.DecodeString(input.Box)
	if err != nil || input.Sequence == 0 {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	view := s.findScreen(w, r, input.ID)
	if view == nil {
		return
	}
	s.mu.Lock()
	rights := view.phone.access
	s.mu.Unlock()
	s.screen.mu.Lock()
	defer s.screen.mu.Unlock()
	if view.ended != "" || !view.active {
		writeJSON(w, http.StatusConflict, view.reply())
		return
	}
	hash := sha256.Sum256(sealed)
	if input.Sequence == view.inputs && hash == view.inputHash {
		// A repeated request must not click or type twice.
		writeJSON(w, http.StatusOK, view.inputReply)
		return
	}
	if input.Sequence != view.inputs+1 {
		s.endScreenLocked(view, screenFailed)
		writeJSON(w, http.StatusConflict, screenReply{Result: "conflict"})
		return
	}
	message, ok := secretbox.Open(nil, sealed, screenNonce(screenFromPhone, input.Sequence), &view.key)
	var events []ScreenEvent
	if !ok || !strictJSON(message, &events) || !validScreenEvents(events) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	view.inputs, view.inputHash = input.Sequence, hash
	view.lastTouch = time.Now()
	view.inputReply = screenReply{Result: s.applyScreen(view, rights, events), Next: view.inputs + 1}
	s.armScreenLocked(view)
	if view.ended == "" {
		// Show the effect without waiting for the next regular capture.
		close(view.changed)
		view.changed = make(chan struct{})
	}
	writeJSON(w, http.StatusOK, view.inputReply)
}

// The caller holds s.screen.mu, so input from one phone stays in order.
func (s *Server) applyScreen(view *screenView, rights Access, events []ScreenEvent) string {
	events = slices.DeleteFunc(events, func(event ScreenEvent) bool { return event.Kind == "touch" })
	if len(events) == 0 {
		return string(Sent)
	}
	if !view.control {
		return "view_only"
	}
	for _, event := range events {
		typing := event.Kind == "key" || event.Kind == "text"
		if typing && !rights.Has(UseInput) || !typing && !rights.Has(UsePointer) {
			return "permission_denied"
		}
	}
	if view.holdTimer != nil {
		view.holdTimer.Stop()
	}
	view.holdTimer = nil
	result := s.options.Screen.Input(int(view.shown.Load()), events)
	// A lost connection must not leave a mouse button pressed on the PC.
	view.holdTimer = time.AfterFunc(screenHold, func() {
		s.screen.mu.Lock()
		defer s.screen.mu.Unlock()
		if view.ended == "" {
			s.options.Screen.Release()
		}
	})
	return string(result)
}

func strictJSON(data []byte, target any) bool {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}
