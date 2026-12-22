package receiver

import (
	"net/http"
	"time"
)

const (
	phoneLatencyLease     = 15 * time.Second
	phoneLatencyTimeout   = 5 * time.Second
	phoneLatencyFreshness = 20 * time.Second
)

// Only the phone selected in the local Sources tab is asked to echo a probe.
// The receiver times the echo, excluding the wait for the phone's next poll.
type phoneLatencyProbe struct {
	id, sequence          uint64
	lease, sent, received time.Time
	milliseconds          int64
}

func (s *Server) WatchPhoneLatency(id uint64) *int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	p := &s.phoneLatency
	if id != p.id || !now.Before(p.lease) {
		*p = phoneLatencyProbe{id: id, sequence: p.sequence}
	}
	p.lease = now.Add(phoneLatencyLease)
	if id == 0 || p.received.IsZero() || now.Sub(p.received) >= phoneLatencyFreshness {
		return nil
	}
	value := p.milliseconds
	return &value
}

func (p *phoneLatencyProbe) offer(id uint64, now time.Time) uint64 {
	if id != p.id || !now.Before(p.lease) || now.Sub(p.sent) < phoneLatencyTimeout {
		return 0
	}
	p.sequence++
	p.sent = now
	return p.sequence
}

func (s *Server) phoneLatencyReply(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Probe uint64 `json:"probe"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	p, now := &s.phoneLatency, time.Now()
	if phone.device.ID != p.id || input.Probe == 0 || input.Probe != p.sequence || p.sent.IsZero() ||
		!p.received.Before(p.sent) || !now.Before(p.lease) || now.Sub(p.sent) >= phoneLatencyTimeout {
		writeJSON(w, http.StatusConflict, errorInfo{"latency_probe_expired"})
		return
	}
	p.received = now
	p.milliseconds = now.Sub(p.sent).Round(time.Millisecond).Milliseconds()
	writeJSON(w, http.StatusOK, struct{}{})
}
