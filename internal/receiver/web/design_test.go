package uiassets

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestReleasedDropsOnlyPlannedMarkup(t *testing.T) {
	page := "a<!-- planned --><b>\n1</b><!-- /planned -->c<!-- note -->d<!-- planned -->2<!-- /planned -->e"
	if got := Released(page); got != "ac<!-- note -->de" {
		t.Fatal(got)
	}
}

var vietnamese = regexp.MustCompile(`[ăâđêôơưĂÂĐÊÔƠƯ\x{00C0}-\x{00D6}\x{00D8}-\x{00F6}\x{00F8}-\x{00FF}\x{1EA0}-\x{1EF9}]`)

// The scripts run after the first paint, so the markup itself must be in the
// default language. Overview keeps its Vietnamese source next to data-en.
func TestPagesStartInEnglish(t *testing.T) {
	for _, name := range []string{"index.html", "../../localui/web/index.html"} {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		page := Released(string(content))
		if !strings.Contains(page, `<html lang="en">`) {
			t.Errorf("%s does not start in English", name)
		}
		for _, own := range translatedParts {
			if before, rest, ok := strings.Cut(page, own[0]); ok {
				_, after, _ := strings.Cut(rest, own[1])
				page = before + after
			}
		}
		page = regexp.MustCompile(`(?s)<noscript>.*?</noscript>|<!--.*?-->`).ReplaceAllString(page, "")
		for _, tag := range regexp.MustCompile(`<[a-z][^>]*>[^<]*`).FindAllString(page, -1) {
			if vietnamese.MatchString(tag) {
				t.Errorf("%s: Vietnamese markup: %s", name, tag)
			}
		}
	}
}

// dashboard.js, calendar.js and market.js translate these parts from Vietnamese.
var translatedParts = [][2]string{
	{`<main class="dashboard"`, "</main>"}, {`<main class="calendar"`, "</main>"}, {`<dialog class="cal-sheet"`, "</dialog>"},
	{`<main class="market"`, "</main>"}, {`<dialog class="cal-sheet mk-sheet" id="mk-sheet"`, "</dialog>"}, {`<dialog class="cal-sheet mk-sheet" id="mk-finder"`, "</dialog>"},
}

func TestOverviewLabelsHaveEnglish(t *testing.T) {
	page, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	var overview string
	for _, own := range translatedParts {
		_, part, ok := strings.Cut(string(page), own[0])
		part, _, closed := strings.Cut(part, own[1])
		if !ok || !closed {
			t.Fatal("missing", own[0])
		}
		overview += own[0] + part
	}
	// These elements are filled in by dashboard.js, which has both languages.
	dynamic := regexp.MustCompile(`\bid="db-(clock-location|timer-status|weather-card|pomodoro)"`)
	for _, tag := range regexp.MustCompile(`<[a-z][^>]*>[^<]*`).FindAllString(overview, -1) {
		open, text, _ := strings.Cut(tag, ">")
		if dynamic.MatchString(open) {
			continue
		}
		if vietnamese.MatchString(text) && !strings.Contains(open, `data-en="`) {
			t.Errorf("text without English: %s", tag)
		}
		if vietnamese.MatchString(open) && !strings.Contains(open, `data-en-label="`) {
			t.Errorf("label without English: %s", tag)
		}
	}
}
