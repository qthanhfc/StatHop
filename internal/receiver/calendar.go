package receiver

import (
	"errors"
	"net/http"
	"time"

	"syncvoice/internal/overview"
)

// CalendarOptions is the calendar page of the phone. The functions run on
// request goroutines.
type CalendarOptions struct {
	Read   func() overview.PhoneAgenda
	Change func(overview.AgendaChange) error
	// OpenMeeting opens the video meeting of an event on the PC.
	OpenMeeting func(eventID string) bool
}

func (s *Server) registerCalendar() {
	s.mux.HandleFunc("GET /api/calendar", s.calendar)
	s.mux.HandleFunc("POST /api/calendar/changes", s.calendarChange)
	s.mux.HandleFunc("POST /api/calendar/meeting", s.calendarMeeting)
}

// calendarPhone checks the session. It reports whether this phone may open a
// meeting on the PC.
func (s *Server) calendarPhone(w http.ResponseWriter, r *http.Request) (canOpen, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	switch {
	case phone == nil || phone.disconnected || s.closed:
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
	case !phone.access.Has(ViewDashboard):
		writeJSON(w, http.StatusForbidden, errorInfo{"dashboard_denied"})
	case s.options.Calendar.Read == nil:
		writeJSON(w, http.StatusNotFound, errorInfo{"calendar_unavailable"})
	default:
		return s.canOpenMeetings(phone), true
	}
	return false, false
}

func (s *Server) canOpenMeetings(phone *phoneSession) bool {
	return s.options.Calendar.OpenMeeting != nil && phone.access.Has(OpenApps)
}

// agendaRevision also changes with the rights of the phone, because the page
// shows a button for them.
func agendaRevision(revision string, canOpen bool) string {
	if canOpen {
		return revision + "+"
	}
	return revision
}

type calendarPage struct {
	overview.PhoneAgenda
	CanOpen bool `json:"canOpen,omitempty"`
}

func (s *Server) writeCalendar(w http.ResponseWriter, canOpen bool) {
	page := calendarPage{s.options.Calendar.Read(), canOpen}
	page.Revision = agendaRevision(page.Revision, canOpen)
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	if canOpen, ok := s.calendarPhone(w, r); ok {
		s.writeCalendar(w, canOpen)
	}
}

func (s *Server) calendarChange(w http.ResponseWriter, r *http.Request) {
	var change overview.AgendaChange
	if !readJSON(w, r, &change) {
		return
	}
	canOpen, ok := s.calendarPhone(w, r)
	if !ok {
		return
	}
	if s.options.Calendar.Change == nil {
		writeJSON(w, http.StatusNotFound, errorInfo{"calendar_unavailable"})
		return
	}
	switch err := s.options.Calendar.Change(change); {
	case err == nil:
		s.writeCalendar(w, canOpen)
	case errors.Is(err, overview.ErrAgendaInvalid):
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
	case errors.Is(err, overview.ErrAgendaMissing):
		writeJSON(w, http.StatusNotFound, errorInfo{"agenda_item_missing"})
	case errors.Is(err, overview.ErrAgendaFull):
		writeJSON(w, http.StatusConflict, errorInfo{"agenda_full"})
	default:
		writeJSON(w, http.StatusServiceUnavailable, errorInfo{"agenda_not_saved"})
	}
}

// calendarMeeting has the same limits as opening an app from the phone.
func (s *Server) calendarMeeting(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	canOpen, ok := s.calendarPhone(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	phone := s.sessionLocked(bearerToken(r))
	refused := ""
	switch {
	case phone == nil || !canOpen:
		refused = "permission_denied"
	case !s.remoteRequestInLAN(r):
		refused = "lan_required"
	case phone.controlPaused:
		refused = "control_paused"
	}
	s.mu.Unlock()
	if refused != "" {
		writeJSON(w, http.StatusForbidden, errorInfo{refused})
		return
	}
	if !s.options.Calendar.OpenMeeting(body.ID) {
		writeJSON(w, http.StatusNotFound, errorInfo{"meeting_unavailable"})
		return
	}
	s.mu.Lock()
	phone.controlUntil = time.Now().Add(1500 * time.Millisecond)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
}
