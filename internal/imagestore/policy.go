package imagestore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Policy struct {
	ReserveMiB     int64
	SessionMiB     int64
	KeepChatImages bool
}

var ErrReserve = errors.New("disk free-space reserve reached")

func DefaultPolicy() Policy { return Policy{ReserveMiB: 256, SessionMiB: 1024} }
func (p Policy) Valid() bool {
	return p.ReserveMiB >= 16 && p.ReserveMiB <= 65536 && p.SessionMiB >= 1 && p.SessionMiB <= 1048576
}
func (s *Settings) Policy() Policy { s.mu.RLock(); defer s.mu.RUnlock(); return s.policy }
func (s *Settings) SetPolicy(p Policy) error {
	if !p.Valid() || s.settings == "" {
		return os.ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(s.settings)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".policy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(p)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, "receive-policy.json"))
	}
	if err == nil {
		s.policy = p
	}
	return err
}
func ensureSpace(dir string, size, reserveMiB int64) error {
	available, err := diskAvailable(dir)
	if err != nil {
		return err
	}
	if size < 0 || reserveMiB < 0 || available < uint64(size)+(uint64(reserveMiB)<<20) {
		return ErrReserve
	}
	return nil
}
