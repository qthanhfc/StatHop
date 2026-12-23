package overview

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func change(t *testing.T, a Agenda, now time.Time, c AgendaChange) Agenda {
	t.Helper()
	next, err := a.With(c, now)
	if err != nil || !next.Valid() {
		t.Fatalf("%+v: %v", c, err)
	}
	return next
}

func TestAgendaKeepsWhatThePhoneAdds(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 42, 0, 0, hanoiTime)
	empty := NewAgenda()
	a := change(t, empty, now, AgendaChange{Action: "reminder_save", Title: "  Gửi   báo giá ", Date: "2026-12-23", Time: "16:30"})
	a = change(t, a, now, AgendaChange{Action: "countdown_save", Title: "Sinh nhật", Date: "2027-03-08"})
	if len(empty.Reminders) != 0 || a.Reminders[0].Title != "Gửi báo giá" || a.Reminders[0].Told || a.Countdowns[0].Date != "2027-03-08" {
		t.Fatalf("%+v %+v", empty, a)
	}
	id := a.Reminders[0].ID
	done := change(t, a, now, AgendaChange{Action: "reminder_done", ID: id, Done: true})
	if a.Reminders[0].Done || !done.Reminders[0].Done {
		t.Fatal("the change reached the previous agenda")
	}
	// Another time makes it a new reminder.
	moved := change(t, done, now, AgendaChange{Action: "reminder_save", ID: id, Title: "Gửi báo giá", Date: "2026-12-24", Time: "08:00"})
	if r := moved.Reminders[0]; r.Done || r.Told || r.ID != id || len(moved.Reminders) != 1 {
		t.Fatalf("%+v", moved)
	}
	moved = change(t, moved, now, AgendaChange{Action: "reminder_delete", ID: id})
	moved = change(t, moved, now, AgendaChange{Action: "countdown_delete", ID: moved.Countdowns[0].ID})
	if len(moved.Reminders)+len(moved.Countdowns) != 0 {
		t.Fatalf("%+v", moved)
	}
	for _, bad := range []AgendaChange{
		{Action: "reminder_save", Title: " ", Date: "2026-12-23", Time: "16:30"}, {Action: "reminder_save", Title: "x", Date: "2026-02-30", Time: "16:30"},
		{Action: "reminder_save", Title: "x", Date: "2026-12-23", Time: "24:00"}, {Action: "reminder_save", Title: "x", Date: "2026-12-23", Time: "7:30"},
		{Action: "reminder_save", Title: strings.Repeat("x", 121), Date: "2026-12-23", Time: "16:30"}, {Action: "reminder_save", Title: "a\x00b", Date: "2026-12-23", Time: "16:30"},
		{Action: "countdown_save", Title: "x", Date: "2027"}, {Action: "lead", Minutes: 7}, {Action: "lead", ID: "../etc", Minutes: 5}, {Action: "format"}, {},
	} {
		if _, err := a.With(bad, now); !errors.Is(err, ErrAgendaInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	for _, action := range []string{"reminder_save", "reminder_done", "reminder_delete", "countdown_save", "countdown_delete"} {
		if _, err := a.With(AgendaChange{Action: action, ID: "0123456789abcdef", Title: "x", Date: "2026-12-23", Time: "16:30"}, now); !errors.Is(err, ErrAgendaMissing) {
			t.Errorf("%s: %v", action, err)
		}
	}
	for range agendaReminders {
		a.Reminders = append(a.Reminders, Reminder{ID: newAgendaID(), Title: "x", Date: "2026-01-01", Time: "08:00"})
	}
	add := AgendaChange{Action: "reminder_save", Title: "x", Date: "2026-12-23", Time: "16:30"}
	if _, err := a.With(add, now); !errors.Is(err, ErrAgendaFull) {
		t.Fatal(err)
	}
	// Old done reminders make room.
	for i := range a.Reminders[1:] {
		a.Reminders[i+1].Done = true
	}
	if a = change(t, a, now, add); len(a.Reminders) != 2 {
		t.Fatal(len(a.Reminders))
	}
}

func TestAgendaNotifiesOnce(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 42, 0, 0, hanoiTime)
	meeting := CalendarEvent{ID: "00000000000000aa", Title: "Giao ban", Start: now.Add(48 * time.Minute), End: now.Add(90 * time.Minute), Place: "Phòng 2", Meeting: "https://zoom.us/j/1"}
	quiet := CalendarEvent{ID: "00000000000000bb", Title: "Im lặng", Start: meeting.Start, End: meeting.End}
	events := []CalendarEvent{{ID: "00000000000000cc", Title: "Cả ngày", Start: now.Add(5 * time.Minute), Day: "2026-12-23", Days: 1}, meeting, quiet}
	a := NewAgenda()
	a = change(t, a, now, AgendaChange{Action: "lead", ID: quiet.ID, Minutes: 0})
	a = change(t, a, now, AgendaChange{Action: "reminder_save", Title: "Gọi khách", Date: "2026-12-23", Time: "10:00"})
	a = change(t, a, now, AgendaChange{Action: "reminder_save", Title: "Đã qua", Date: "2026-12-23", Time: "09:00"})
	var told []string
	step := func(at time.Time) {
		var notices []AgendaNotice
		a, notices = a.Due(events, at)
		for _, n := range notices {
			told = append(told, at.Format("15:04 ")+n.Title+" "+n.Place)
		}
	}
	for minute := range 120 {
		step(now.Add(time.Duration(minute) * time.Minute))
	}
	if want := []string{"10:00 Gọi khách ", "10:20 Giao ban Zoom"}; !slices.Equal(told, want) {
		t.Fatalf("%q", told)
	}
	if len(a.Told) != 0 {
		t.Fatal("started events stayed in the file")
	}
	// The PC was off at that time. A restart within a day still tells it once.
	told = nil
	a = change(t, a, now, AgendaChange{Action: "reminder_save", Title: "Tối", Date: "2026-12-23", Time: "20:00"})
	a = change(t, a, now, AgendaChange{Action: "reminder_save", Title: "Xong rồi", Date: "2026-12-23", Time: "20:00"})
	a = change(t, a, now, AgendaChange{Action: "reminder_done", ID: a.Reminders[len(a.Reminders)-1].ID, Done: true})
	step(now.AddDate(0, 0, 1).Add(-time.Hour))
	step(now.AddDate(0, 0, 1))
	if len(told) != 1 || !strings.Contains(told[0], "Tối") {
		t.Fatalf("%q", told)
	}
	before := a.Reminders
	if next, notices := a.Due(nil, now.AddDate(0, 0, 9)); len(notices) != 0 || &next.Reminders[0] != &before[0] {
		t.Fatal("nothing was due")
	}
}

func TestPhoneAgendaHasNoLinks(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 42, 0, 0, hanoiTime)
	a := NewAgenda()
	a = change(t, a, now, AgendaChange{Action: "reminder_save", Title: "Việc riêng", Date: "2026-12-23", Time: "10:00"})
	a = change(t, a, now, AgendaChange{Action: "countdown_save", Title: "Ngày riêng", Date: "2027-01-10"})
	a = change(t, a, now, AgendaChange{Action: "lead", ID: "00000000000000aa", Minutes: 30})
	page := NewPhoneAgenda(a, []CalendarEvent{{ID: "00000000000000aa", Title: "Họp riêng", Start: now, End: now.Add(time.Hour), Place: "Chỗ riêng", Meeting: "https://zoom.us/j/1?pwd=secret"}})
	data, err := json.Marshal(page)
	if err != nil || strings.Contains(string(data), "secret") || !strings.Contains(string(data), `"meeting":"Zoom"`) || !strings.Contains(string(data), `"lead":30`) {
		t.Fatal(string(data), err)
	}
	hidden, _ := json.Marshal(page.WithoutTitles())
	if strings.Contains(string(hidden), "riêng") || page.Events[0].Title == "" || page.Reminders[0].Title == "" || page.Countdowns[0].Title == "" {
		t.Fatal(string(hidden))
	}
	none, _ := json.Marshal(NewPhoneAgenda(NewAgenda(), nil))
	if string(none) != `{"revision":"","linked":false,"events":[],"reminders":[],"countdowns":[],"lead":10}` {
		t.Fatal(string(none))
	}
}
