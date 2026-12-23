package overview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	ical "github.com/emersion/go-ical"
)

const (
	calendarLimit = 8 << 20
	calendarItems = 4 // Rows on the PC card.
	calendarAhead = 30

	// The phone shows whole months, from last month to a year ahead.
	calendarEvents = 600
	calendarRepeat = 400
	calendarMonths = 12
)

var (
	ErrCalendarFormat = errors.New("invalid iCalendar data")
	ErrCalendarFile   = errors.New("could not read the iCalendar file")
	calendarClient    = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || CalendarURL(req.URL.String()) == nil || req.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		req.Header.Del("Referer")
		return nil
	}}
)

type CalendarEvent struct {
	Title string
	Start time.Time
	Day   string `json:",omitempty"`

	// The rest is for the phone's calendar page.
	ID string `json:"-"`
	// Days counts the days of an all-day event. End belongs to the other events.
	Days    int       `json:"-"`
	End     time.Time `json:"-"`
	Place   string    `json:"-"`
	Meeting string    `json:"-"`
}

type CalendarPreview struct {
	Events  []CalendarEvent
	Partial bool
	All     []CalendarEvent `json:"-"`
}

func CalendarURL(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 || len(raw) > 4096 {
		return nil
	}
	if strings.HasPrefix(raw, "webcal://") {
		raw = "https://" + strings.TrimPrefix(raw, "webcal://")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil
	}
	return u
}

func ReadCalendar(ctx context.Context, kind, source string, now time.Time) (CalendarPreview, error) {
	var data []byte
	var err error
	if kind == "file" {
		f, openErr := os.Open(source)
		if openErr != nil {
			return CalendarPreview{}, ErrCalendarFile
		}
		defer f.Close()
		if stat, statErr := f.Stat(); statErr != nil || !stat.Mode().IsRegular() {
			return CalendarPreview{}, ErrCalendarFile
		}
		data, err = readUtilityBody(f, calendarLimit)
	} else {
		u := CalendarURL(source)
		if u == nil {
			return CalendarPreview{}, ErrSourceRead
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return CalendarPreview{}, ErrSourceRead
		}
		req.Header.Set("Accept", "text/calendar, */*;q=0.1")
		resp, err := calendarClient.Do(req)
		if err != nil {
			return CalendarPreview{}, ErrSourceRead
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return CalendarPreview{}, ErrSourceRead
		}
		data, err = readUtilityBody(resp.Body, calendarLimit)
		if err != nil {
			return CalendarPreview{}, err
		}
	}
	if err != nil {
		return CalendarPreview{}, err
	}
	return parseCalendar(ctx, data, now)
}

func parseCalendar(ctx context.Context, data []byte, now time.Time) (CalendarPreview, error) {
	data = bytes.TrimPrefix(bytes.TrimSpace(data), []byte{0xef, 0xbb, 0xbf})
	calendar, err := ical.NewDecoder(bytes.NewReader(data)).Decode()
	if err != nil {
		return CalendarPreview{}, ErrCalendarFormat
	}
	loc := now.Location()
	from := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loc)
	until := time.Date(now.Year(), now.Month()+calendarMonths+1, 1, 0, 0, 0, 0, loc)
	events := calendar.Events()
	type occurrence struct {
		uid string
		at  int64
	}
	overrides := map[occurrence]bool{}
	for _, event := range events {
		original, err := event.Props.DateTime(ical.PropRecurrenceID, loc)
		uid, _ := event.Props.Text(ical.PropUID)
		if err == nil && uid != "" && !original.IsZero() {
			overrides[occurrence{uid, original.Unix()}] = true
		}
	}
	var preview CalendarPreview
	var attempts = 100000
	clipped := false
	for _, event := range events {
		if ctx.Err() != nil {
			return CalendarPreview{}, ErrSourceRead
		}
		status, _ := event.Status()
		if status == ical.EventCancelled {
			continue
		}
		start, startErr := event.DateTimeStart(loc)
		end, endErr := event.DateTimeEnd(loc)
		if startErr != nil || endErr != nil || start.IsZero() || end.Before(start) {
			preview.Partial = true
			continue
		}
		prop := event.Props.Get(ical.PropDateTimeStart)
		allDay := prop.ValueType() == ical.ValueDate
		title, _ := event.Props.Text(ical.PropSummary)
		title = utilityText(title)
		uid, _ := event.Props.Text(ical.PropUID)
		meeting := eventMeeting(event)
		place, _ := event.Props.Text(ical.PropLocation)
		place = eventPlace(place)
		length := end.Sub(start)
		add := func(at time.Time) bool {
			if !at.Before(until) || !at.After(from) && !at.Add(length).After(from) {
				return false
			}
			item := CalendarEvent{ID: eventID(uid, title, at), Title: title, Start: at, Place: place, Meeting: meeting}
			if allDay {
				item.Day, item.Days = at.Format(time.DateOnly), max(1, int((length+12*time.Hour)/(24*time.Hour)))
			} else {
				item.End = at.Add(length)
			}
			preview.All = append(preview.All, item)
			return true
		}
		if event.Props.Get(ical.PropRecurrenceID) != nil || event.Props.Get(ical.PropRecurrenceRule) == nil {
			add(start)
			continue
		}
		// EXDATE and RDATE can carry multiple comma-separated dates per property.
		for _, name := range []string{ical.PropExceptionDates, ical.PropRecurrenceDates} {
			var dates []ical.Prop
			for _, prop := range event.Props[name] {
				for _, value := range strings.Split(prop.Value, ",") {
					prop.Value = value
					dates = append(dates, prop)
				}
			}
			event.Props[name] = dates
		}
		set, err := event.RecurrenceSet(loc)
		if err != nil || set == nil {
			preview.Partial = true
			add(start)
			continue
		}
		if rule := set.GetRRule(); rule.OrigOptions.Until.IsZero() || until.Before(rule.OrigOptions.Until) {
			rule.Until(until)
		}
		next := set.Iterator()
		for added := 0; added < calendarRepeat; {
			if attempts <= 0 {
				clipped = true
				break
			}
			attempts--
			if attempts%256 == 0 && ctx.Err() != nil {
				return CalendarPreview{}, ErrSourceRead
			}
			at, ok := next()
			if !ok || !at.Before(until) {
				break
			}
			if !overrides[occurrence{uid, at.Unix()}] && add(at) {
				added++
			}
		}
	}
	preview.Partial = preview.Partial || clipped
	slices.SortStableFunc(preview.All, func(a, b CalendarEvent) int { return a.Start.Compare(b.Start) })
	soon := now.AddDate(0, 0, calendarAhead)
	for _, event := range preview.All {
		if len(preview.Events) < calendarItems && event.Start.Before(soon) && (!event.Start.Before(now) || event.ends().After(now)) {
			preview.Events = append(preview.Events, event)
		}
	}
	if extra := len(preview.All) - calendarEvents; extra > 0 {
		// A full calendar gives up its past first and then its far end.
		past := 0
		for past < extra && !preview.All[past].ends().After(now) {
			past++
		}
		preview.All = preview.All[past:][:calendarEvents]
		preview.Partial = true
	}
	return preview, nil
}

func (event CalendarEvent) ends() time.Time {
	if event.Day != "" {
		return event.Start.AddDate(0, 0, event.Days)
	}
	return event.End
}

// eventID stays the same between two reads, so a phone can name the event
// without receiving its link.
func eventID(uid, title string, at time.Time) string {
	if uid == "" {
		uid = title
	}
	sum := sha256.Sum256([]byte(uid + "\x00" + at.UTC().Format(time.RFC3339)))
	return hex.EncodeToString(sum[:8])
}

var linkText = regexp.MustCompile(`https://[^\s<>"'\\]+`)

// eventPlace drops links. The phone shows the name of the meeting service instead.
func eventPlace(place string) string {
	return utilityText(strings.Trim(linkText.ReplaceAllString(place, ""), " \t\r\n;,|-"))
}

// eventMeeting finds the video meeting of an event. Anyone who sends an
// invitation chooses these links, so only known meeting services count.
func eventMeeting(event ical.Event) string {
	for _, name := range []string{"X-GOOGLE-CONFERENCE", "X-MICROSOFT-SKYPETEAMSMEETINGURL", "CONFERENCE", ical.PropURL, ical.PropLocation, ical.PropDescription} {
		for _, prop := range event.Props[name] {
			text := prop.Value
			if parts, err := prop.TextList(); err == nil {
				text = strings.Join(parts, " ")
			}
			for _, link := range linkText.FindAllString(text, 20) {
				link = strings.TrimRight(link, ".,;)]")
				if MeetingService(link) != "" {
					return link
				}
			}
		}
	}
	return ""
}

// MeetingService names the service behind a meeting link, or returns nothing for
// any other address.
func MeetingService(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || len(link) > 2048 || strings.Trim(u.Path, "/") == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	on := func(domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }
	switch {
	case host == "meet.google.com":
		return "Google Meet"
	case on("zoom.us") || on("zoom.com"):
		// An invitation also links to phone numbers and help pages.
		for _, join := range []string{"/j/", "/w/", "/s/", "/my/", "/wc/"} {
			if strings.HasPrefix(u.Path, join) {
				return "Zoom"
			}
		}
	case host == "teams.microsoft.com" || host == "teams.live.com" || host == "teams.cloud.microsoft":
		if strings.HasPrefix(u.Path, "/meet/") || strings.HasPrefix(u.Path, "/l/meetup-join/") {
			return "Microsoft Teams"
		}
	case on("webex.com"):
		return "Webex"
	case host == "whereby.com":
		return "Whereby"
	case host == "meet.jit.si":
		return "Jitsi Meet"
	}
	return ""
}
