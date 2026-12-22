package overview

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPhoneCalendarDropsPastEvents(t *testing.T) {
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, hanoiTime)
	preview := CalendarPreview{Events: []CalendarEvent{
		{Title: "Hôm qua", Start: now.AddDate(0, 0, -1), Day: "2026-12-21"},
		{Title: "Họp sáng", Start: now.Add(-2 * time.Hour)},
		{Title: "Đang họp", Start: now.Add(-20 * time.Minute)},
		{Title: "Cả ngày", Start: now.Add(-14 * time.Hour), Day: "2026-12-22"},
		{Title: "Tối nay", Start: now.Add(5 * time.Hour)},
	}}
	calendar := NewPhoneCalendar(preview, now, true, now)
	var titles []string
	for _, event := range calendar.Events {
		titles = append(titles, event.Title)
	}
	if strings.Join(titles, ",") != "Đang họp,Cả ngày,Tối nay" || !calendar.Stale || !calendar.Updated.Equal(now) {
		t.Fatalf("calendar = %+v", calendar)
	}
	empty, err := json.Marshal(NewPhoneCalendar(CalendarPreview{}, time.Time{}, false, now))
	if err != nil || string(empty) != `{"events":[]}` {
		t.Fatal(string(empty), err)
	}
}

func TestGitHubRunStates(t *testing.T) {
	for _, test := range []struct{ status, conclusion, want string }{
		{"queued", "", "queued"}, {"waiting", "", "queued"}, {"in_progress", "", "running"},
		{"completed", "success", "success"}, {"completed", "failure", "failure"}, {"completed", "timed_out", "failure"},
		{"completed", "cancelled", "neutral"}, {"completed", "skipped", "neutral"},
	} {
		if got := (GitHubRun{Status: test.status, Conclusion: test.conclusion}).State(); got != test.want {
			t.Errorf("%s/%s = %s, want %s", test.status, test.conclusion, got, test.want)
		}
	}
	ci := NewPhoneCI("owner/repo", nil, time.Time{}, false)
	if data, _ := json.Marshal(ci); string(data) != `{"repo":"owner/repo","runs":[]}` {
		t.Fatal(string(data))
	}
}

func TestLayoutCanHideExtraCards(t *testing.T) {
	layout := DefaultDashboardLayout()
	layout.HideExtra = []string{"calendar", "ai"}
	if err := layout.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]string{{"calendar", "calendar"}, {"music"}} {
		layout.HideExtra = invalid
		if layout.Validate() == nil {
			t.Errorf("accepted %v", invalid)
		}
	}
}
