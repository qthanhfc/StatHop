package receiver

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"time"
)

const (
	rememberContext   = "StatHop reconnect v1\n"
	oldContext        = "SyncVoice reconnect v1\n" // Pages that were open during an update.
	rememberProofTTL  = 30 * time.Second
	maxRememberProofs = 256
)

type rememberProof struct {
	key         string
	until       time.Time
	interactive bool
}

func (s *Server) rememberChallenge(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Key         string `json:"key"`
		Interactive bool   `json:"interactive,omitempty"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	store := s.options.Remembered
	if s.closed || store == nil {
		writeJSON(w, http.StatusNotFound, errorInfo{"remember_unavailable"})
		return
	}
	if _, ok := store.phone(input.Key); !ok {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"device_unknown"})
		return
	}
	if !input.Interactive && s.pausedPhones[input.Key] {
		writeJSON(w, http.StatusConflict, errorInfo{"resume_required"})
		return
	}
	now := time.Now()
	for nonce, proof := range s.proofs {
		if !now.Before(proof.until) {
			delete(s.proofs, nonce)
		}
	}
	if len(s.proofs) >= maxRememberProofs {
		writeJSON(w, http.StatusTooManyRequests, errorInfo{"retry_later"})
		return
	}
	nonce := rand.Text()
	if s.proofs == nil {
		s.proofs = make(map[string]rememberProof)
	}
	s.proofs[nonce] = rememberProof{key: input.Key, until: now.Add(rememberProofTTL), interactive: input.Interactive}
	writeJSON(w, http.StatusOK, map[string]string{"challenge": nonce})
}

func (s *Server) rememberConnect(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Challenge string `json:"challenge"`
		Signature string `json:"signature"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(input.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	token, created, status := s.redeemRememberProof(input.Challenge, signature, r.UserAgent())
	if status != http.StatusOK {
		if status == http.StatusConflict {
			writeJSON(w, status, errorInfo{"resume_required"})
		} else {
			writeJSON(w, status, errorInfo{"invalid_proof"})
		}
		return
	}
	if created && s.paired != nil {
		s.paired(s, time.Time{})
	}
	s.sessionResponse(w, token, true)
}

func (s *Server) redeemRememberProof(nonce string, signature []byte, userAgent string) (string, bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	proof, ok := s.proofs[nonce]
	delete(s.proofs, nonce)
	if s.closed || !ok || !time.Now().Before(proof.until) {
		return "", false, http.StatusUnauthorized
	}
	if !proof.interactive && s.pausedPhones[proof.key] {
		return "", false, http.StatusConflict
	}
	phone, trusted := s.options.Remembered.phone(proof.key)
	key, valid := rememberedPublicKey(proof.key)
	if !trusted || !valid ||
		!ed25519.Verify(key, []byte(rememberContext+nonce), signature) && !ed25519.Verify(key, []byte(oldContext+nonce), signature) {
		return "", false, http.StatusUnauthorized
	}
	delete(s.pausedPhones, proof.key)
	if token, existing := s.activeRememberedSession(proof.key); existing != nil {
		return token, false, http.StatusOK
	}
	var random [sessionBytes]byte
	rand.Read(random[:])
	token := base64.RawURLEncoding.EncodeToString(random[:])
	s.openSessionLocked(token, userAgent, phone.Access, phone.Lifetime, phone)
	return token, true, http.StatusOK
}

// These helpers are called with the receiver lock held.
func (s *Server) activeRememberedSession(key string) (string, *phoneSession) {
	for token, phone := range s.sessions {
		if phone.rememberedKey == key && s.sessionLocked(token) != nil {
			return token, phone
		}
	}
	return "", nil
}

func (s *Server) clearRememberProofs(key string) {
	for nonce, proof := range s.proofs {
		if proof.key == key {
			delete(s.proofs, nonce)
		}
	}
}

func (s *Server) ForgetPhone(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.forgetPhoneLocked(key)
}

func (s *Server) ForgetDevice(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, phone := range s.sessions {
		if phone.device.ID == id && phone.rememberedKey != "" {
			return s.forgetPhoneLocked(phone.rememberedKey)
		}
	}
	return ErrDeviceNotFound
}

func (s *Server) forgetPhoneLocked(key string) error {
	if s.options.Remembered == nil {
		return ErrDeviceNotFound
	}
	if err := s.options.Remembered.Forget(key); err != nil {
		return err
	}
	delete(s.pausedPhones, key)
	s.clearRememberProofs(key)
	s.endLastingShareLocked(key)
	for token, phone := range s.sessions {
		if phone.rememberedKey == key {
			s.revokeLocked(token, phone)
		}
	}
	return nil
}
