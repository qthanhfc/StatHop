package receiver

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
)

const pairingCodeTries = 3

// PairingCode is a phone that scanned the QR code and still has to repeat the
// number shown on the PC. Empty Digits mean that the PC can stop showing it.
type PairingCode struct {
	Digits   string
	Device   string
	DeviceEN string
	Expires  time.Time
	// Refused is set after too many wrong numbers.
	Refused bool
}

type pendingPairing struct {
	code, token string
	digits      string
	tries       int
	access      Access
	lifetime    time.Duration
	deadline    time.Time
	timer       *time.Timer
}

// confirmPairingLocked returns zero when claimPairing may continue under the
// same lock, or the status to answer with.
func (s *Server) confirmPairingLocked(code, token, userAgent, digits string) (int, any) {
	now := time.Now()
	if p := s.confirming; p != nil && now.Before(p.deadline) && sameSecret(p.code, code) && sameSecret(p.token, token) {
		digits = strings.ReplaceAll(digits, " ", "")
		switch {
		case digits == "":
			return http.StatusAccepted, map[string]bool{"confirm": true}
		case sameSecret(p.digits, digits):
			s.endConfirmLocked()
			s.code, s.pairAccess, s.pairLifetime, s.deadline = p.code, p.access, p.lifetime, p.deadline
			return 0, nil
		}
		p.tries--
		if p.tries > 0 {
			return http.StatusForbidden, struct {
				Error string `json:"error"`
				Left  int    `json:"left"`
			}{"pair_code_wrong", p.tries}
		}
		s.endConfirmLocked()
		s.log().Warn("pairing refused", "reason", "wrong number")
		s.showPairingCode(PairingCode{Refused: true})
		return http.StatusGone, errorInfo{"pair_expired"}
	}
	if s.options.ConfirmPairing == nil || !s.options.ConfirmPairing() || s.closed || s.sessionLocked(token) != nil ||
		!sameSecret(s.code, code) || !now.Before(s.deadline) {
		return 0, nil // claimPairing decides.
	}
	// The QR code is used up, so a second phone cannot join or see a new number.
	s.code = ""
	s.endConfirmLocked()
	number, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	p := &pendingPairing{code: code, token: token, digits: fmt.Sprintf("%06d", number), tries: pairingCodeTries,
		access: s.pairAccess, lifetime: s.pairLifetime, deadline: now.Add(PairingLifetime)}
	p.timer = time.AfterFunc(PairingLifetime, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.confirming == p {
			s.confirming = nil
			s.showPairingCode(PairingCode{})
		}
	})
	s.confirming = p
	platform := phonePlatform(userAgent)
	shown := PairingCode{Digits: p.digits, Device: platform, DeviceEN: platform, Expires: p.deadline}
	if platform == "" {
		shown.Device, shown.DeviceEN = "Điện thoại", "Phone"
	}
	s.showPairingCode(shown)
	return http.StatusAccepted, map[string]bool{"confirm": true}
}

func (s *Server) endConfirmLocked() {
	if p := s.confirming; p != nil {
		p.timer.Stop()
		s.confirming = nil
	}
}

// showPairingCode is called with the server lock held, so the PC must not call
// back into the server before it returns.
func (s *Server) showPairingCode(code PairingCode) {
	if s.options.PairingCode != nil {
		s.options.PairingCode(s, code)
	}
}
