package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"syncvoice/internal/overview"
)

func TestAgendaStoreSurvivesRestartAndDamage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "SyncVoice", "agenda.json")
	var s agendaStore
	if s.change(overview.AgendaChange{Action: "lead", Minutes: 5}) == nil {
		t.Fatal("a change before loading was accepted")
	}
	if err := s.load(path); err != nil {
		t.Fatal(err)
	}
	first := s.currentRevision(false)
	if first == "" || s.read(false).Lead != overview.AgendaLead || s.read(false).Linked {
		t.Fatalf("%q %+v", first, s.read(false))
	}
	var phones sync.WaitGroup
	for range 8 {
		phones.Go(func() {
			if err := s.change(overview.AgendaChange{Action: "reminder_save", Title: "Việc riêng", Date: "2099-01-05", Time: "16:30"}); err != nil {
				t.Error(err)
			}
			s.read(true)
		})
	}
	phones.Wait()
	if s.currentRevision(false) == first || s.currentRevision(true) == s.currentRevision(false) {
		t.Fatal("the phone cannot see the change")
	}
	if page := s.read(true); page.Reminders[0].Title != "" || page.Revision != s.currentRevision(true) {
		t.Fatalf("%+v", page)
	}
	var again agendaStore
	if err := again.load(path); err != nil || len(again.read(false).Reminders) != 8 || again.currentRevision(false) != s.currentRevision(false) {
		t.Fatal(err, again.read(false))
	}
	if err := os.WriteFile(path, []byte(`{"reminders":[{"id":"x"}],"lead":10}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := again.load(path); err == nil || len(again.read(false).Reminders) != 0 {
		t.Fatal("a damaged file was accepted")
	}
	if kept, err := os.ReadFile(path + ".damaged"); err != nil || !strings.Contains(string(kept), "reminders") {
		t.Fatal("the damaged file was not kept", err)
	}
	if err := again.change(overview.AgendaChange{Action: "lead", Minutes: 5}); err != nil {
		t.Fatal(err)
	}
}

func TestAgendaTickTellsEachEventOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agenda.json")
	d := &desktop{}
	if err := d.agenda.load(path); err != nil {
		t.Fatal(err)
	}
	zone, _ := time.LoadLocation("Asia/Ho_Chi_Minh")
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, zone)
	d.dashboard.overview.weatherPlace = overview.HanoiWeatherPlace()
	source := agendaSource{linked: true, updated: now}
	data := overview.CalendarPreview{All: []overview.CalendarEvent{{ID: "00000000000000aa", Title: "Giao ban", Start: now.Add(30 * time.Minute), End: now.Add(time.Hour), Meeting: "https://zoom.us/j/1"}}}
	before := d.agenda.currentRevision(false)
	if notices := d.agenda.tick(source, data, zone, now); len(notices) != 0 || d.agenda.currentRevision(false) == before {
		t.Fatal(notices)
	}
	revision := d.agenda.currentRevision(false)
	at := now.Add(21 * time.Minute)
	notices := d.agenda.tick(source, data, zone, at)
	if len(notices) != 1 {
		t.Fatal(notices)
	}
	title, body := d.agendaNotice(notices[0], at)
	if title != "Giao ban" || body != "10:30 · còn 9 phút · Zoom" {
		t.Fatalf("%q %q", title, body)
	}
	d.locked = true
	if title, body = d.agendaNotice(notices[0], at); strings.Contains(title+body, "Giao ban") || strings.Contains(body, "Zoom") {
		t.Fatalf("a locked window told %q %q", title, body)
	}
	source.updated = at // The same calendar was read again.
	var restarted agendaStore
	if err := restarted.load(path); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*agendaStore{&d.agenda, &restarted} {
		if again := s.tick(source, data, zone, at.Add(time.Minute)); len(again) != 0 {
			t.Fatal("told twice")
		}
	}
	if d.agenda.currentRevision(false) != revision {
		t.Fatal("phones would read an unchanged calendar again")
	}
	if d.agenda.meeting("00000000000000aa") == "" || d.agenda.meeting("https://evil.example") != "" || d.openMeeting("nothing") {
		t.Fatal("wrong meeting")
	}
}

func TestAgendaFollowsTheClockOfThePhone(t *testing.T) {
	d := &desktop{}
	d.dashboard.overview.weatherPlace = overview.WeatherPlace{Timezone: "Europe/Paris"}
	if d.clockZone().String() != "Europe/Paris" {
		t.Fatal(d.clockZone())
	}
	d.options.TimeZone = "Asia/Tokyo"
	if d.clockZone().String() != "Asia/Tokyo" {
		t.Fatal(d.clockZone())
	}
	d.options.TimeZone = overview.ClockSystem
	if d.clockZone() != time.Local {
		t.Fatal(d.clockZone())
	}
}
