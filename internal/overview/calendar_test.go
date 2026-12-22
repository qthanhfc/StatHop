package overview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCalendarPreviewRespectsExceptionsAndAllDayDates(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, loc)
	data := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//StatHop test//EN
BEGIN:VEVENT
UID:series@test
DTSTART;TZID=Asia/Ho_Chi_Minh:20261220T100000
DTEND;TZID=Asia/Ho_Chi_Minh:20261220T110000
RRULE:FREQ=DAILY;COUNT=5
EXDATE;TZID=Asia/Ho_Chi_Minh:20261221T100000,20261222T100000
SUMMARY:Cuộc họp định kỳ
END:VEVENT
BEGIN:VEVENT
UID:series@test
RECURRENCE-ID;TZID=Asia/Ho_Chi_Minh:20261223T100000
DTSTART;TZID=Asia/Ho_Chi_Minh:20261223T150000
SUMMARY:Cuộc họp đã dời
END:VEVENT
BEGIN:VEVENT
UID:day@test
DTSTART;VALUE=DATE:20261221
SUMMARY:Cả ngày\, kiểm thử
END:VEVENT
BEGIN:VEVENT
UID:cancel@test
DTSTART:20261222T100000Z
STATUS:CANCELLED
SUMMARY:Đã hủy
END:VEVENT
END:VCALENDAR
`
	file := filepath.Join(t.TempDir(), "calendar.ics")
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(data, "\n", "\r\n")), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCalendar(context.Background(), "file", file, now)
	if err != nil || got.Partial || len(got.Events) != 3 {
		t.Fatalf("calendar = %+v, %v", got, err)
	}
	if got.Events[0].Day != "2026-12-21" || got.Events[0].Title != "Cả ngày, kiểm thử" ||
		got.Events[1].Start.In(loc).Hour() != 15 || got.Events[1].Title != "Cuộc họp đã dời" ||
		got.Events[2].Start.In(loc).Day() != 24 || got.Events[2].Start.In(loc).Hour() != 10 {
		t.Fatalf("unexpected calendar entries: %+v", got.Events)
	}
	if _, err := parseCalendar(context.Background(), []byte("<html>login</html>"), now); !errors.Is(err, ErrCalendarFormat) {
		t.Fatalf("unexpected result for invalid calendar: %v", err)
	}
}

func TestCalendarHTTPSLink(t *testing.T) {
	if u := CalendarURL(" webcal://calendar.example/user.ics?key=opaque "); u == nil || u.Scheme != "https" || u.RawQuery != "key=opaque" {
		t.Fatal("webcal link did not become HTTPS")
	}
	for _, input := range []string{"http://calendar.example/a.ics", "file:///private.ics", "https://u:p@calendar.example/a.ics", "https://"} {
		if CalendarURL(input) != nil {
			t.Errorf("unsupported link accepted: %q", input)
		}
	}
}
