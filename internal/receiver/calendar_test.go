package receiver

import (
	"errors"
	"net/http"
	"testing"

	"syncvoice/internal/overview"
)

func TestCalendarFollowsTheRightsOfThePhone(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	get := func(token string) int { return request(server, http.MethodGet, "/api/calendar", token, "").Code }
	const viewer, files = "viewer-phone", "files-phone"
	server.mu.Lock()
	server.openSessionLocked(phoneToken, "iPhone", FullAccess, SessionLifetime, RememberedPhone{})
	server.openSessionLocked(viewer, "Android", ViewDashboard, SessionLifetime, RememberedPhone{})
	server.openSessionLocked(files, "Android", ReceiveFiles|SendFiles, SessionLifetime, RememberedPhone{})
	server.mu.Unlock()
	if get(phoneToken) != http.StatusNotFound {
		t.Fatal("a PC without a calendar answered")
	}

	var opened []string
	var changes []overview.AgendaChange
	var problem error
	server.options.Dashboard = func() overview.PhoneDashboard { return overview.PhoneDashboard{Agenda: "r1"} }
	server.options.Calendar = CalendarOptions{
		Read: func() overview.PhoneAgenda { return overview.PhoneAgenda{Revision: "r1", Linked: true} },
		Change: func(c overview.AgendaChange) error {
			changes = append(changes, c)
			return problem
		},
		OpenMeeting: func(id string) bool {
			opened = append(opened, id)
			return id == "known"
		},
	}
	for token, want := range map[string]int{phoneToken: http.StatusOK, viewer: http.StatusOK, files: http.StatusForbidden, "stranger": http.StatusUnauthorized, "": http.StatusUnauthorized} {
		if got := get(token); got != want {
			t.Errorf("%q: %d, want %d", token, got, want)
		}
	}
	// The dashboard names the revision that the calendar has for the same phone.
	for token, canOpen := range map[string]bool{phoneToken: true, viewer: false} {
		page := decodeJSON[calendarPage](t, request(server, http.MethodGet, "/api/calendar", token, ""))
		board := decodeJSON[overview.PhoneDashboard](t, request(server, http.MethodGet, "/api/dashboard", token, ""))
		if page.CanOpen != canOpen || page.Revision != board.Agenda || !page.Linked {
			t.Errorf("%q: %+v %q", token, page, board.Agenda)
		}
	}

	post := func(path, token, body string, want int) {
		t.Helper()
		assertStatus(t, request(server, http.MethodPost, path, token, body), want)
	}
	post("/api/calendar/changes", viewer, `{"action":"reminder_save","title":"Gọi khách","date":"2026-12-23","time":"16:30"}`, http.StatusOK)
	post("/api/calendar/changes", files, `{"action":"reminder_save"}`, http.StatusForbidden)
	post("/api/calendar/changes", phoneToken, `{"action":"reminder_save","path":"C:\\x"}`, http.StatusBadRequest)
	if len(changes) != 1 || changes[0].Title != "Gọi khách" || changes[0].Time != "16:30" {
		t.Fatalf("%+v", changes)
	}
	for err, want := range map[error]int{overview.ErrAgendaInvalid: 400, overview.ErrAgendaMissing: 404, overview.ErrAgendaFull: 409, errors.New("disk full"): 503} {
		problem = err
		post("/api/calendar/changes", phoneToken, `{"action":"lead","minutes":5}`, want)
	}

	post("/api/calendar/meeting", phoneToken, `{"id":"known"}`, http.StatusOK)
	post("/api/calendar/meeting", phoneToken, `{"id":"https://evil.example"}`, http.StatusNotFound)
	post("/api/calendar/meeting", viewer, `{"id":"known"}`, http.StatusForbidden)
	server.mu.Lock()
	server.sessionLocked(phoneToken).controlPaused = true
	server.mu.Unlock()
	post("/api/calendar/meeting", phoneToken, `{"id":"known"}`, http.StatusForbidden)
	if len(opened) != 2 {
		t.Fatalf("%q", opened)
	}
}
