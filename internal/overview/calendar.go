package overview

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	ical "github.com/emersion/go-ical"
)

const (
	calendarLimit = 8 << 20
	calendarItems = 4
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
}

type CalendarPreview struct {
	Events  []CalendarEvent
	Partial bool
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
	until := now.AddDate(0, 0, 30)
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
		add := func(at time.Time) bool {
			if !at.Before(until) || at.Before(now) && !at.Add(end.Sub(start)).After(now) {
				return false
			}
			item := CalendarEvent{Title: title, Start: at}
			if allDay {
				item.Day = at.Format(time.DateOnly)
			}
			preview.Events = append(preview.Events, item)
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
		uid, _ := event.Props.Text(ical.PropUID)
		next := set.Iterator()
		for added := 0; added < calendarItems; {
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
	slices.SortStableFunc(preview.Events, func(a, b CalendarEvent) int { return a.Start.Compare(b.Start) })
	preview.Events = preview.Events[:min(len(preview.Events), calendarItems)]
	return preview, nil
}
