package receiver

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"syncvoice/internal/overview"
)

type DashboardTarget struct {
	Key, Name string
	Online    bool
	Layout    *overview.DashboardLayoutVersion
}

var errDashboardAccess = errors.New("device does not have dashboard access")

func (s *RememberedPhones) DashboardTargets(english bool) []DashboardTarget {
	var targets []DashboardTarget
	if s == nil {
		return targets
	}
	for _, phone := range s.Phones() {
		if phone.Access.Has(ViewDashboard) {
			targets = append(targets, DashboardTarget{
				Key: "phone:" + phone.Key, Name: phone.Name(english), Layout: phone.Layout,
			})
		}
	}
	return targets
}

func (s *Server) DashboardTargets(english bool) []DashboardTarget {
	s.mu.Lock()
	defer s.mu.Unlock()
	targets := s.options.Remembered.DashboardTargets(english)
	for token, phone := range s.sessions {
		if s.sessionLocked(token) == nil {
			continue
		}
		key := "session:" + strconv.FormatUint(phone.device.ID, 10)
		if phone.rememberedKey != "" {
			key = "phone:" + phone.rememberedKey
		}
		index := slices.IndexFunc(targets, func(target DashboardTarget) bool { return target.Key == key })
		if !phone.access.Has(ViewDashboard) {
			if index >= 0 {
				targets = slices.Delete(targets, index, index+1)
			}
			continue
		}
		target := DashboardTarget{
			Key: key, Name: phone.device.Name(english), Layout: phone.layout,
			Online: time.Since(phone.lastSeen) < presenceLifetime,
		}
		if index < 0 {
			targets = append(targets, target)
		} else {
			targets[index] = target
		}
	}
	slices.SortFunc(targets, func(a, b DashboardTarget) int {
		if name := cmp.Compare(a.Name, b.Name); name != 0 {
			return name
		}
		return cmp.Compare(a.Key, b.Key)
	})
	return targets
}

func nextDashboardLayout(draft overview.DashboardLayout, previous *overview.DashboardLayoutVersion) overview.DashboardLayoutVersion {
	revision := time.Now().UnixMilli()
	if previous != nil && revision <= previous.Revision {
		revision = previous.Revision + 1
	}
	return overview.DashboardLayoutVersion{Revision: revision, Draft: draft}
}

func (s *RememberedPhones) applyDashboardLayout(key string, draft overview.DashboardLayout) (*overview.DashboardLayoutVersion, error) {
	if s == nil {
		return nil, ErrDeviceNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Phones = slices.Clone(next.Phones)
	for i, phone := range next.Phones {
		if phone.Key != key {
			continue
		}
		if !phone.Access.Has(ViewDashboard) {
			return nil, errDashboardAccess
		}
		version := nextDashboardLayout(draft, phone.Layout)
		next.Phones[i].Layout = &version
		return &version, s.save(next)
	}
	return nil, ErrDeviceNotFound
}

func (s *RememberedPhones) ApplyDashboardLayout(target string, draft overview.DashboardLayout) error {
	if err := draft.Validate(); err != nil {
		return err
	}
	key, ok := strings.CutPrefix(target, "phone:")
	if !ok {
		return ErrDeviceNotFound
	}
	_, err := s.applyDashboardLayout(key, draft)
	return err
}

func (s *Server) ApplyDashboardLayout(target string, draft overview.DashboardLayout) error {
	if err := draft.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if key, remembered := strings.CutPrefix(target, "phone:"); remembered {
		_, phone := s.activeRememberedSession(key)
		if phone != nil && !phone.access.Has(ViewDashboard) {
			return errDashboardAccess
		}
		version, err := s.options.Remembered.applyDashboardLayout(key, draft)
		if err == nil && phone != nil {
			phone.layout = version
		}
		return err
	}
	id, ok := strings.CutPrefix(target, "session:")
	if !ok {
		return ErrDeviceNotFound
	}
	for token, phone := range s.sessions {
		if phone.rememberedKey == "" && strconv.FormatUint(phone.device.ID, 10) == id && s.sessionLocked(token) != nil {
			if !phone.access.Has(ViewDashboard) {
				return errDashboardAccess
			}
			version := nextDashboardLayout(draft, phone.layout)
			phone.layout = &version
			return nil
		}
	}
	return ErrDeviceNotFound
}

func (s *RememberedPhones) receiveDashboardLayout(key string, version overview.DashboardLayoutVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Phones = slices.Clone(next.Phones)
	for i, phone := range next.Phones {
		if phone.Key == key && phone.Layout != nil && phone.Layout.Revision == version.Revision {
			next.Phones[i].Layout = &version
			return s.save(next)
		}
	}
	return ErrDeviceNotFound
}

func (s *Server) dashboardLayoutReceipt(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Revision int64 `json:"revision"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	switch {
	case phone == nil:
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
	case !phone.access.Has(ViewDashboard):
		writeJSON(w, http.StatusForbidden, errorInfo{"dashboard_denied"})
	case phone.layout == nil || phone.layout.Revision != body.Revision:
		writeJSON(w, http.StatusConflict, errorInfo{"layout_changed"})
	default:
		if !phone.layout.Received {
			received := *phone.layout
			received.Received = true
			if phone.rememberedKey != "" {
				if err := s.options.Remembered.receiveDashboardLayout(phone.rememberedKey, received); err != nil {
					writeJSON(w, http.StatusServiceUnavailable, errorInfo{"layout_receipt_unavailable"})
					return
				}
			}
			phone.layout = &received
		}
		writeJSON(w, http.StatusOK, map[string]bool{"received": true})
	}
}
