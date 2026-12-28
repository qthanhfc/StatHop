package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/lxn/win"
	"stathop/internal/overview"
	"stathop/internal/userdata"
)

// calendarIdlePeriod keeps event notifications current while no phone is open.
const calendarIdlePeriod = 15 * time.Minute

const agendaLimit = 256 << 10

// agendaStore holds the calendar page. Phones read and change it on request
// goroutines, and the UI thread adds the connected calendar.
type agendaStore struct {
	mu       sync.Mutex
	path     string
	agenda   overview.Agenda
	zone     *time.Location
	source   agendaSource
	events   []overview.CalendarEvent
	partial  bool
	revision string
}

// agendaSource tells two states of the connected calendar apart.
type agendaSource struct {
	linked, stale bool
	updated       time.Time
}

func agendaPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "agenda.json")
	}
	return ""
}

func (s *agendaStore) load(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path, s.agenda, s.zone = path, overview.NewAgenda(), time.Local
	defer s.revise()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	saved := overview.NewAgenda()
	if err == nil && len(data) > agendaLimit {
		err = errors.New("file is too large")
	}
	if err == nil {
		err = json.Unmarshal(data, &saved)
	}
	if err == nil && !saved.Valid() {
		err = errors.New("file is damaged")
	}
	if err != nil {
		// The next change must not replace the only copy of the reminders.
		return errors.Join(err, os.Rename(path, path+".damaged"))
	}
	s.agenda = saved
	return nil
}

// revise expects the lock.
func (s *agendaStore) revise() {
	page := s.page()
	page.Updated = time.Time{} // Reading the same calendar again changes nothing.
	data, _ := json.Marshal(page)
	sum := sha256.Sum256(data)
	s.revision = hex.EncodeToString(sum[:6])
}

func (s *agendaStore) page() overview.PhoneAgenda {
	page := overview.NewPhoneAgenda(s.agenda, s.events)
	page.Linked, page.Stale, page.Updated, page.Partial = s.source.linked, s.source.stale, s.source.updated, s.partial
	return page
}

func (s *agendaStore) set(next overview.Agenda) error {
	if err := writeOverviewJSON(s.path, next); err != nil {
		return err
	}
	s.agenda = next
	return nil
}

func (s *agendaStore) change(c overview.AgendaChange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.zone == nil {
		return errors.New("agenda is not loaded")
	}
	next, err := s.agenda.With(c, time.Now().In(s.zone))
	if err != nil {
		return err
	}
	if err := s.set(next); err != nil {
		return err
	}
	s.revise()
	return nil
}

func (s *agendaStore) replace(next overview.Agenda) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.set(next); err != nil {
		return err
	}
	s.revise()
	return nil
}

func (s *agendaStore) snapshot() overview.Agenda {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agenda
}

func (s *agendaStore) read(private bool) overview.PhoneAgenda {
	s.mu.Lock()
	defer s.mu.Unlock()
	page := s.page()
	page.Revision = s.revisionFor(private)
	if private {
		page = page.WithoutTitles()
	}
	return page
}

func (s *agendaStore) currentRevision(private bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revisionFor(private)
}

func (s *agendaStore) revisionFor(private bool) string {
	if private && s.revision != "" {
		return s.revision + "-private"
	}
	return s.revision
}

func (s *agendaStore) meeting(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, event := range s.events {
		if event.ID == id && overview.MeetingService(event.Meeting) != "" {
			return event.Meeting
		}
	}
	return ""
}

// tick takes over the connected calendar and returns the notifications for now.
func (s *agendaStore) tick(source agendaSource, preview overview.CalendarPreview, zone *time.Location, now time.Time) []overview.AgendaNotice {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.zone = zone
	if source != s.source {
		s.source, s.events, s.partial = source, preview.All, preview.Partial
		s.revise()
	}
	next, notices := s.agenda.Due(s.events, now.In(zone))
	if len(notices) > 0 || len(next.Told) != len(s.agenda.Told) {
		if s.set(next) != nil {
			s.agenda = next // Do not repeat the notification every second.
		}
	} else {
		s.agenda = next
	}
	return notices
}

// clockZone is the zone of the clock on the phone. Reminders follow it.
func (d *desktop) clockZone() *time.Location {
	zone := d.options.TimeZone
	if zone == overview.ClockSystem {
		return time.Local
	}
	if zone == "" {
		zone = d.dashboard.overview.weatherPlace.Timezone
	}
	if loc, err := time.LoadLocation(zone); err == nil && zone != "" {
		return loc
	}
	return time.Local
}

func (d *desktop) tickAgenda(now time.Time, phoneActive bool) {
	u := &d.dashboard.overview.utilities
	if u.calendarKind() != "" && (phoneActive || now.Sub(u.calendar.started) >= calendarIdlePeriod) {
		d.refreshUtilitySources("calendar", now, false)
	}
	source := agendaSource{linked: u.calendarKind() != "", stale: u.calendar.stale(now), updated: u.calendar.updated}
	for _, notice := range d.agenda.tick(source, u.calendar.data, d.clockZone(), now) {
		title, body := d.agendaNotice(notice, now)
		d.logger().Info("agenda notification", "event", notice.Event)
		if d.tray != nil {
			_ = d.tray.ShowInfo(title, body)
		}
	}
}

func (d *desktop) agendaNotice(notice overview.AgendaNotice, now time.Time) (title, body string) {
	at := notice.At.In(d.clockZone())
	clock := at.Format("15:04")
	if d.options.Hour12 {
		clock = at.Format("3:04 PM")
	}
	title = notice.Title
	if notice.Event {
		minutes := int((notice.At.Sub(now) + 30*time.Second) / time.Minute)
		body = fmt.Sprintf(d.text("%s · còn %d phút", "%s · in %d min"), clock, max(1, minutes))
		if notice.Place != "" && !d.locked {
			body += " · " + notice.Place
		}
		if title == "" || d.locked {
			title = d.text("Sự kiện sắp bắt đầu", "Upcoming event")
		}
		return title, body
	}
	if d.locked {
		title = d.text("Nhắc việc", "Reminder")
	}
	return title, d.text("Nhắc việc lúc ", "Reminder for ") + clock
}

func (d *desktop) phoneAgenda() overview.PhoneAgenda {
	return d.agenda.read(d.currentPhoneOptions().display.Private)
}

// openMeeting runs on a request goroutine. The link comes from the calendar on
// this PC and leads to a known meeting service.
func (d *desktop) openMeeting(id string) bool {
	link := d.agenda.meeting(id)
	if link == "" {
		return false
	}
	target, err := windows.UTF16PtrFromString(link)
	if err == nil {
		err = windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), target, nil, nil, win.SW_SHOWNORMAL)
	}
	d.logger().Info("meeting opened from phone", "ok", err == nil)
	return err == nil
}
