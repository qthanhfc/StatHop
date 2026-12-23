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

func TestCalendarPageGetsWholeMonthsAndMeetings(t *testing.T) {
	loc := hanoiTime
	now := time.Date(2026, 12, 23, 9, 42, 0, 0, loc)
	data := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//StatHop test//EN
BEGIN:VEVENT
UID:daily
DTSTART:20200101T033000Z
DTEND:20200101T041500Z
RRULE:FREQ=DAILY
SUMMARY:Giao ban
LOCATION:Phòng 2\, https://company.zoom.us/j/123?pwd=abc
END:VEVENT
BEGIN:VEVENT
UID:trip
DTSTART;VALUE=DATE:20261230
DTEND;VALUE=DATE:20270103
SUMMARY:Nghỉ lễ
END:VEVENT
BEGIN:VEVENT
UID:old
DTSTART:20261105T020000Z
DTEND:20261105T030000Z
SUMMARY:Tháng trước
DESCRIPTION:Tham gia: <a href="https://meet.google.com/abc-defg-hij">link</a>\nGọi https://evil.example/j/1
END:VEVENT
BEGIN:VEVENT
UID:older
DTSTART:20261005T020000Z
DTEND:20261005T030000Z
SUMMARY:Quá cũ
END:VEVENT
END:VCALENDAR
`
	got, err := parseCalendar(context.Background(), []byte(strings.ReplaceAll(data, "\n", "\r\n")), now)
	if err != nil || got.Partial || len(got.Events) != calendarItems {
		t.Fatalf("%v %+v", err, got.Events)
	}
	find := func(title string) (found []CalendarEvent) {
		for _, event := range got.All {
			if event.Title == title {
				found = append(found, event)
			}
		}
		return found
	}
	// November 2026 to December 2027 starts on the first and ends on the last day.
	daily := find("Giao ban")
	if len(daily) != 400 || daily[0].Start.In(loc).Format(time.DateOnly) != "2026-11-01" || daily[0].End.Sub(daily[0].Start) != 45*time.Minute ||
		daily[0].Place != "Phòng 2" || daily[0].Meeting != "https://company.zoom.us/j/123?pwd=abc" || daily[0].ID == daily[1].ID {
		t.Fatalf("%d %+v", len(daily), daily[0])
	}
	if trip := find("Nghỉ lễ"); len(trip) != 1 || trip[0].Day != "2026-12-30" || trip[0].Days != 4 || !trip[0].End.IsZero() {
		t.Fatalf("%+v", trip)
	}
	if old := find("Tháng trước"); len(old) != 1 || old[0].Meeting != "https://meet.google.com/abc-defg-hij" || len(find("Quá cũ")) != 0 {
		t.Fatalf("%+v", old)
	}
	again, _ := parseCalendar(context.Background(), []byte(data), now.Add(time.Hour))
	if again.All[0].ID != got.All[0].ID {
		t.Fatal("an event changed its ID between two reads")
	}
}

func TestMeetingLinksOnlyNameKnownServices(t *testing.T) {
	for link, want := range map[string]string{
		"https://meet.google.com/abc-defg-hij": "Google Meet", "https://us02web.zoom.us/j/1?pwd=x": "Zoom",
		"https://teams.microsoft.com/l/meetup-join/19%3ameeting": "Microsoft Teams", "https://teams.live.com/meet/123": "Microsoft Teams",
		"https://acme.webex.com/meet/an": "Webex",
		"https://us02web.zoom.us/u/kabc": "", "https://teams.microsoft.com/meetingOptions/?x=1": "", "https://meet.google.com": "", "https://meet.google.com/": "",
		"http://meet.google.com/abc": "", "https://meet.google.com.evil.example/abc": "", "https://evilzoom.us/j/1": "",
		"https://user@zoom.us/j/1": "", "https://zoom.us:8443/j/1": "", "file:///c:/windows": "", "zoommtg://zoom.us/join": "", "": "",
	} {
		if got := MeetingService(link); got != want {
			t.Errorf("%s = %q, want %q", link, got, want)
		}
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
