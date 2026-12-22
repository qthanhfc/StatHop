package receiver

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	trackpadLease     = 2500 * time.Millisecond
	trackpadMaxEvents = 16
	trackpadMaxDelta  = 4096
)

// TrackpadEvent contains relative motion, a mouse action or a whitelisted modifier.
// Scroll deltas use Windows wheel units (120 per notch), not screen positions.
type TrackpadEvent struct {
	Kind   string `json:"kind"`
	DX     int32  `json:"dx,omitempty"`
	DY     int32  `json:"dy,omitempty"`
	Button string `json:"button,omitempty"`
	Key    string `json:"key,omitempty"`
}

type TrackpadOptions struct {
	Apply     func([]TrackpadEvent) Delivery
	Release   func()
	Modifiers bool
}

// TrackpadPreferences are shared by the PC and paired phones.
type TrackpadPreferences struct {
	Speed           float64 `json:"speed"`
	SpeedRevision   uint64  `json:"speedRevision"`
	Acceleration    bool    `json:"acceleration"`
	NaturalScroll   bool    `json:"naturalScroll"`
	Vibrate         bool    `json:"vibrate"`
	TwoFinger       string  `json:"twoFinger"`
	SwipeHorizontal string  `json:"swipeHorizontal"`
	SwipeUp         string  `json:"swipeUp"`
	HoldDrag        bool    `json:"holdDrag"`
}

func DefaultTrackpadPreferences() TrackpadPreferences {
	return TrackpadPreferences{Speed: 2, NaturalScroll: true, TwoFinger: "right", SwipeHorizontal: "off", SwipeUp: "off", HoldDrag: true}
}

func (p TrackpadPreferences) Valid() bool {
	return p.Speed >= 0.5 && p.Speed <= 3 && slices.Contains([]string{"right", "left", "off"}, p.TwoFinger) &&
		slices.Contains([]string{"switch", "off"}, p.SwipeHorizontal) && slices.Contains([]string{"task-view", "off"}, p.SwipeUp)
}

func (o TrackpadOptions) available() bool { return o.Apply != nil && o.Release != nil }

type trackpadState struct {
	mu          sync.Mutex
	owner       *phoneSession
	id          string
	expires     time.Time
	timer       *time.Timer
	lastInput   time.Time
	idleTimeout time.Duration
	sequence    uint64
	digest      [sha256.Size]byte
	preferences *TrackpadPreferences
}

type trackpadFrame struct {
	ID       string          `json:"id"`
	Sequence uint64          `json:"sequence"`
	Events   []TrackpadEvent `json:"events"`
}

type trackpadResponse struct {
	Result      string               `json:"result"`
	Next        uint64               `json:"next,omitempty"`
	LeaseMS     int64                `json:"leaseMs,omitempty"`
	Modifiers   bool                 `json:"modifiers,omitempty"`
	Preferences *TrackpadPreferences `json:"preferences,omitempty"`
}

// lockTrackpad preserves the session -> pointer lock order used by Disconnect
// and Close. Native mouse work and its expiry timer never hold the text lock.
func (s *Server) lockTrackpad(w http.ResponseWriter, r *http.Request) (*phoneSession, bool, bool) {
	s.mu.Lock()
	phone := s.sessionLocked(bearerToken(r))
	if s.closed || phone == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return nil, false, false
	}
	if !phone.access.Has(UsePointer) {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return nil, false, false
	}
	if phone.controlPaused || !s.remoteRequestInLAN(r) {
		result := "control_paused"
		if !phone.controlPaused {
			result = "lan_required"
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, trackpadResponse{Result: result})
		return nil, false, false
	}
	if !s.options.Trackpad.available() {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, trackpadResponse{Result: "unsupported"})
		return nil, false, false
	}
	modifiers := s.options.Trackpad.Modifiers && phone.access.Has(UseInput)
	s.trackpad.mu.Lock()
	s.mu.Unlock()
	if s.trackpad.owner != nil {
		s.trackpad.expireLocked(s.options.Trackpad, time.Now())
	}
	return phone, modifiers, true
}

func validTrackpadID(id string) bool {
	data, err := base64.RawURLEncoding.Strict().DecodeString(id)
	return err == nil && len(data) == 16 && len(id) == 22
}

func (s *Server) startTrackpad(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if !validTrackpadID(input.ID) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	phone, modifiers, ok := s.lockTrackpad(w, r)
	if !ok {
		return
	}
	p := &s.trackpad
	defer p.mu.Unlock()
	if r.Context().Err() != nil {
		writeJSON(w, http.StatusRequestTimeout, trackpadResponse{Result: "inactive"})
		return
	}
	if p.owner != nil && (p.owner != phone || p.id != input.ID) {
		writeJSON(w, http.StatusConflict, trackpadResponse{Result: "busy"})
		return
	}
	if p.owner == nil {
		p.owner, p.id, p.sequence = phone, input.ID, 0
		p.digest = [sha256.Size]byte{}
		p.lastInput, phone.trackpadIdle = time.Now(), false
	}
	p.renewLocked(s.options.Trackpad)
	writeJSON(w, http.StatusOK, trackpadResponse{Result: "active", Next: p.sequence + 1, LeaseMS: trackpadLease.Milliseconds(), Modifiers: modifiers, Preferences: p.preferences})
}

func validTrackpadEvents(events []TrackpadEvent) bool {
	if len(events) == 0 || len(events) > trackpadMaxEvents {
		return false
	}
	for _, event := range events {
		if event.DX < -trackpadMaxDelta || event.DX > trackpadMaxDelta || event.DY < -trackpadMaxDelta || event.DY > trackpadMaxDelta {
			return false
		}
		if event.Key != "" && event.Kind != "keyDown" && event.Kind != "keyUp" && event.Kind != "gesture" {
			return false
		}
		switch event.Kind {
		case "move", "scroll":
			if event.Button != "" {
				return false
			}
		case "click", "down", "up":
			if (event.Button != "left" && event.Button != "right") || event.DX != 0 || event.DY != 0 {
				return false
			}
		case "keyDown", "keyUp":
			if event.Button != "" || event.DX != 0 || event.DY != 0 {
				return false
			}
			switch event.Key {
			case "ctrl", "alt", "shift", "win":
			default:
				return false
			}
		case "gesture":
			if event.Button != "" || event.DX != 0 || event.DY != 0 {
				return false
			}
			if event.Key != "next-window" && event.Key != "previous-window" && event.Key != "task-view" {
				return false
			}
		case "keepalive":
			if event.Button != "" || event.DX != 0 || event.DY != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *Server) trackpadEvents(w http.ResponseWriter, r *http.Request) {
	var input trackpadFrame
	if !readJSON(w, r, &input) {
		return
	}
	if !validTrackpadID(input.ID) || input.Sequence == 0 || !validTrackpadEvents(input.Events) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	phone, modifiers, ok := s.lockTrackpad(w, r)
	if !ok {
		return
	}
	p := &s.trackpad
	defer p.mu.Unlock()
	if p.owner != phone || p.id != input.ID {
		result := "inactive"
		if phone.trackpadIdle {
			result = "idle"
		}
		writeJSON(w, http.StatusConflict, trackpadResponse{Result: result})
		return
	}
	if r.Context().Err() != nil {
		p.releaseLocked(s.options.Trackpad)
		writeJSON(w, http.StatusRequestTimeout, trackpadResponse{Result: "inactive"})
		return
	}
	if !modifiers {
		for _, event := range input.Events {
			if event.Key != "" {
				writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
				return
			}
		}
	}
	encoded, _ := json.Marshal(input)
	digest := sha256.Sum256(encoded)
	if input.Sequence == p.sequence && digest == p.digest {
		// Retried clicks and relative motion must never be executed twice.
		p.renewLocked(s.options.Trackpad)
		writeJSON(w, http.StatusOK, trackpadResponse{Result: "sent", Next: p.sequence + 1, Preferences: p.preferences})
		return
	}
	if input.Sequence != p.sequence+1 {
		p.releaseLocked(s.options.Trackpad)
		writeJSON(w, http.StatusConflict, trackpadResponse{Result: "conflict"})
		return
	}
	result := s.options.Trackpad.Apply(input.Events)
	if result != Sent {
		p.releaseLocked(s.options.Trackpad)
		writeJSON(w, http.StatusOK, trackpadResponse{Result: string(result)})
		return
	}
	p.sequence, p.digest = input.Sequence, digest
	for _, event := range input.Events {
		if event.Kind != "keepalive" {
			p.lastInput = time.Now()
			break
		}
	}
	p.renewLocked(s.options.Trackpad)
	writeJSON(w, http.StatusOK, trackpadResponse{Result: "sent", Next: p.sequence + 1, Preferences: p.preferences})
}

func (s *Server) stopTrackpad(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	phone, _, ok := s.lockTrackpad(w, r)
	if !ok {
		return
	}
	defer s.trackpad.mu.Unlock()
	if s.trackpad.owner == phone && s.trackpad.id == input.ID {
		s.trackpad.releaseLocked(s.options.Trackpad)
	}
	writeJSON(w, http.StatusOK, trackpadResponse{Result: "stopped"})
}

func (p *trackpadState) renewLocked(options TrackpadOptions) {
	now := time.Now()
	p.expires = now.Add(trackpadLease)
	p.armLocked(options, now)
}

func (p *trackpadState) deadline() time.Time {
	if idle := p.lastInput.Add(p.idleTimeout); p.idleTimeout > 0 && idle.Before(p.expires) {
		return idle
	}
	return p.expires
}

func (p *trackpadState) expireLocked(options TrackpadOptions, now time.Time) bool {
	if now.Before(p.deadline()) {
		return false
	}
	p.owner.trackpadIdle = p.idleTimeout > 0 && !p.expires.Before(p.lastInput.Add(p.idleTimeout))
	p.releaseLocked(options)
	return true
}

func (p *trackpadState) armLocked(options TrackpadOptions, now time.Time) {
	if p.timer != nil {
		p.timer.Stop()
	}
	if p.expireLocked(options, now) {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(p.deadline().Sub(now), func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.timer == timer {
			p.armLocked(options, time.Now())
		}
	})
	p.timer = timer
}

func (p *trackpadState) releaseLocked(options TrackpadOptions) {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if p.owner != nil {
		options.Release()
	}
	p.owner, p.id = nil, ""
	p.sequence = 0
}

// Called with the server session lock held; the expiry callback only needs mu.
func (s *Server) releaseTrackpad(phone *phoneSession) {
	s.trackpad.mu.Lock()
	defer s.trackpad.mu.Unlock()
	if s.trackpad.owner != nil && (phone == nil || s.trackpad.owner == phone) {
		s.trackpad.releaseLocked(s.options.Trackpad)
	}
}
