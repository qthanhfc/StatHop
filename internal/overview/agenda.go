package overview

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	agendaReminders  = 300
	agendaCountdowns = 24
	agendaTitle      = 120
	// AgendaLead is the notice before an event on a new installation, in minutes.
	AgendaLead = 10
	// A reminder that came due while the PC was off still appears within this time.
	agendaLate = 24 * time.Hour
	// Done reminders stay on their day for a while.
	agendaKeep = 60 * 24 * time.Hour

	agendaMinute = "15:04"
)

var agendaLeads = []int{0, 5, 10, 15, 30, 60}

var (
	ErrAgendaInvalid = errors.New("invalid agenda change")
	ErrAgendaFull    = errors.New("the agenda is full")
	ErrAgendaMissing = errors.New("agenda item not found")
)

// Reminder is at a wall clock time, like an alarm. It follows the clock that the
// phone shows, not a fixed instant.
type Reminder struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  string `json:"date"`
	Time  string `json:"time"`
	Done  bool   `json:"done,omitempty"`
	// Told means that the PC has shown the notification.
	Told bool `json:"told,omitempty"`
}

type Countdown struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  string `json:"date"`
}

// Agenda is what a person adds on the phone. The PC keeps it.
type Agenda struct {
	Reminders  []Reminder  `json:"reminders,omitempty"`
	Countdowns []Countdown `json:"countdowns,omitempty"`
	// Lead is the notice before each event in minutes. Leads holds the events
	// with another choice, by event ID.
	Lead  int            `json:"lead"`
	Leads map[string]int `json:"leads,omitempty"`
	// Told lists the events with a shown notification, with their start.
	Told map[string]time.Time `json:"told,omitempty"`
}

func NewAgenda() Agenda { return Agenda{Lead: AgendaLead} }

func (a Agenda) Valid() bool {
	if len(a.Reminders) > agendaReminders || len(a.Countdowns) > agendaCountdowns || !slices.Contains(agendaLeads, a.Lead) ||
		len(a.Leads) > calendarEvents || len(a.Told) > calendarEvents {
		return false
	}
	ids := map[string]bool{}
	known := func(id string) bool {
		fresh := validAgendaID(id) && !ids[id]
		ids[id] = true
		return fresh
	}
	for _, r := range a.Reminders {
		if !known(r.ID) || agendaText(r.Title) != r.Title || r.Title == "" || !validAgendaDay(r.Date) || !validAgendaTime(r.Time) {
			return false
		}
	}
	for _, c := range a.Countdowns {
		if !known(c.ID) || agendaText(c.Title) != c.Title || c.Title == "" || !validAgendaDay(c.Date) {
			return false
		}
	}
	for id, lead := range a.Leads {
		if !validAgendaID(id) || !slices.Contains(agendaLeads, lead) {
			return false
		}
	}
	return true
}

func validAgendaID(id string) bool {
	if len(id) != 16 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func validAgendaDay(day string) bool {
	at, err := time.Parse(time.DateOnly, day)
	return err == nil && at.Year() >= 2000 && at.Year() < 2200
}

func validAgendaTime(clock string) bool {
	_, err := time.Parse(agendaMinute, clock)
	return err == nil && len(clock) == 5
}

// agendaText returns an empty text for a title that is not acceptable.
func agendaText(raw string) string {
	text := strings.Join(strings.Fields(raw), " ")
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > agendaTitle || strings.ContainsFunc(text, unicode.IsControl) {
		return ""
	}
	return text
}

// AgendaChange is one edit from a phone. An empty ID adds an item.
type AgendaChange struct {
	Action  string `json:"action"`
	ID      string `json:"id"`
	Title   string `json:"title"`
	Date    string `json:"date"`
	Time    string `json:"time"`
	Done    bool   `json:"done"`
	Minutes int    `json:"minutes"`
}

// With returns the agenda after a change and leaves the original alone.
func (a Agenda) With(c AgendaChange, now time.Time) (Agenda, error) {
	a.Reminders, a.Countdowns = slices.Clone(a.Reminders), slices.Clone(a.Countdowns)
	leads := make(map[string]int, len(a.Leads))
	for id, lead := range a.Leads {
		leads[id] = lead
	}
	a.Leads = leads
	reminder := slices.IndexFunc(a.Reminders, func(r Reminder) bool { return r.ID == c.ID })
	countdown := slices.IndexFunc(a.Countdowns, func(d Countdown) bool { return d.ID == c.ID })
	title := agendaText(c.Title)
	switch c.Action {
	case "reminder_save":
		if title == "" || !validAgendaDay(c.Date) || !validAgendaTime(c.Time) {
			return a, ErrAgendaInvalid
		}
		next := Reminder{ID: c.ID, Title: title, Date: c.Date, Time: c.Time}
		// A time that has passed needs no notification any more.
		next.Told = !next.at(now.Location()).After(now)
		if c.ID != "" {
			if reminder < 0 {
				return a, ErrAgendaMissing
			}
			next.Done = a.Reminders[reminder].Done && next.Told
			a.Reminders[reminder] = next
			break
		}
		if a.prune(now); len(a.Reminders) >= agendaReminders {
			return a, ErrAgendaFull
		}
		next.ID = newAgendaID()
		a.Reminders = append(a.Reminders, next)
	case "reminder_done":
		if reminder < 0 {
			return a, ErrAgendaMissing
		}
		a.Reminders[reminder].Done = c.Done
	case "reminder_delete":
		if reminder < 0 {
			return a, ErrAgendaMissing
		}
		a.Reminders = slices.Delete(a.Reminders, reminder, reminder+1)
	case "countdown_save":
		if title == "" || !validAgendaDay(c.Date) {
			return a, ErrAgendaInvalid
		}
		if c.ID != "" {
			if countdown < 0 {
				return a, ErrAgendaMissing
			}
			a.Countdowns[countdown] = Countdown{ID: c.ID, Title: title, Date: c.Date}
			break
		}
		if a.prune(now); len(a.Countdowns) >= agendaCountdowns {
			return a, ErrAgendaFull
		}
		a.Countdowns = append(a.Countdowns, Countdown{ID: newAgendaID(), Title: title, Date: c.Date})
	case "countdown_delete":
		if countdown < 0 {
			return a, ErrAgendaMissing
		}
		a.Countdowns = slices.Delete(a.Countdowns, countdown, countdown+1)
	case "lead":
		if !slices.Contains(agendaLeads, c.Minutes) {
			return a, ErrAgendaInvalid
		}
		if c.ID == "" { // For every event.
			a.Lead = c.Minutes
			clear(a.Leads)
			break
		}
		if !validAgendaID(c.ID) {
			return a, ErrAgendaInvalid
		}
		if len(a.Leads) >= calendarEvents {
			return a, ErrAgendaFull
		}
		a.Leads[c.ID] = c.Minutes
	default:
		return a, ErrAgendaInvalid
	}
	return a, nil
}

// prune drops what no page shows any more.
func (a *Agenda) prune(now time.Time) {
	old := now.Add(-agendaKeep).Format(time.DateOnly)
	a.Reminders = slices.DeleteFunc(a.Reminders, func(r Reminder) bool { return r.Done && r.Date < old })
	today := now.Format(time.DateOnly)
	a.Countdowns = slices.DeleteFunc(a.Countdowns, func(c Countdown) bool { return c.Date < today })
}

func newAgendaID() string {
	var raw [8]byte
	rand.Read(raw[:]) // Never fails since Go 1.24.
	return hex.EncodeToString(raw[:])
}

func (r Reminder) at(loc *time.Location) time.Time {
	at, _ := time.ParseInLocation(time.DateOnly+" "+agendaMinute, r.Date+" "+r.Time, loc)
	return at
}

// AgendaNotice is a notification for the PC.
type AgendaNotice struct {
	Title string
	At    time.Time
	Event bool
	Place string
}

// Due returns the notifications for this moment and marks them as shown. The
// location of now is the clock that the phone shows.
func (a Agenda) Due(events []CalendarEvent, now time.Time) (Agenda, []AgendaNotice) {
	var notices []AgendaNotice
	due := func(r Reminder) bool { return !r.Told && !r.at(now.Location()).After(now) }
	if slices.ContainsFunc(a.Reminders, due) {
		a.Reminders = slices.Clone(a.Reminders)
		for i, r := range a.Reminders {
			if !due(r) {
				continue
			}
			a.Reminders[i].Told = true
			if at := r.at(now.Location()); !r.Done && now.Sub(at) < agendaLate {
				notices = append(notices, AgendaNotice{Title: r.Title, At: at})
			}
		}
	}
	told := make(map[string]time.Time, len(a.Told))
	for id, start := range a.Told {
		if start.After(now) {
			told[id] = start
		}
	}
	for _, event := range events {
		lead := a.lead(event.ID)
		if lead == 0 || event.Day != "" || !event.Start.After(now) || event.Start.Sub(now) > time.Duration(lead)*time.Minute {
			continue
		}
		if _, shown := told[event.ID]; shown {
			continue
		}
		told[event.ID] = event.Start
		place := event.Place
		if service := MeetingService(event.Meeting); service != "" {
			place = service
		}
		notices = append(notices, AgendaNotice{Title: event.Title, At: event.Start, Event: true, Place: place})
	}
	a.Told = told
	return a, notices
}

func (a Agenda) lead(id string) int {
	if lead, ok := a.Leads[id]; ok {
		return lead
	}
	return a.Lead
}

// PhoneAgenda is the calendar page of the phone. The calendar's address and the
// meeting links stay on the PC.
type PhoneAgenda struct {
	Revision string `json:"revision"`
	// Linked means that a calendar is connected on the PC.
	Linked     bool            `json:"linked"`
	Updated    time.Time       `json:"updated,omitzero"`
	Stale      bool            `json:"stale,omitempty"`
	Partial    bool            `json:"partial,omitempty"`
	Events     []PhoneEvent    `json:"events"`
	Reminders  []PhoneReminder `json:"reminders"`
	Countdowns []Countdown     `json:"countdowns"`
	Lead       int             `json:"lead"`
}

type PhoneEvent struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end,omitzero"`
	// Day and Days belong to an all-day event, which has no time zone.
	Day     string `json:"day,omitempty"`
	Days    int    `json:"days,omitempty"`
	Place   string `json:"place,omitempty"`
	Meeting string `json:"meeting,omitempty"`
	Lead    int    `json:"lead"`
}

type PhoneReminder struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  string `json:"date"`
	Time  string `json:"time"`
	Done  bool   `json:"done,omitempty"`
}

func NewPhoneAgenda(a Agenda, events []CalendarEvent) PhoneAgenda {
	page := PhoneAgenda{Events: make([]PhoneEvent, 0, len(events)), Reminders: make([]PhoneReminder, 0, len(a.Reminders)),
		Countdowns: append([]Countdown{}, a.Countdowns...), Lead: a.Lead}
	for _, event := range events {
		page.Events = append(page.Events, PhoneEvent{ID: event.ID, Title: event.Title, Start: event.Start.UTC(), End: event.End.UTC(), Day: event.Day,
			Days: event.Days, Place: event.Place, Meeting: MeetingService(event.Meeting), Lead: a.lead(event.ID)})
	}
	for _, r := range a.Reminders {
		page.Reminders = append(page.Reminders, PhoneReminder{ID: r.ID, Title: r.Title, Date: r.Date, Time: r.Time, Done: r.Done})
	}
	return page
}

// WithoutTitles hides what a bystander should not read.
func (p PhoneAgenda) WithoutTitles() PhoneAgenda {
	p.Events, p.Reminders, p.Countdowns = slices.Clone(p.Events), slices.Clone(p.Reminders), slices.Clone(p.Countdowns)
	for i := range p.Events {
		p.Events[i].Title, p.Events[i].Place = "", ""
	}
	for i := range p.Reminders {
		p.Reminders[i].Title = ""
	}
	for i := range p.Countdowns {
		p.Countdowns[i].Title = ""
	}
	return p
}
