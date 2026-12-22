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

func TestOverviewLabelsHaveEnglish(t *testing.T) {
	page, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	_, overview, _ := strings.Cut(string(page), `<main class="dashboard"`)
	overview, _, _ = strings.Cut(overview, "</main>")
	vietnamese := regexp.MustCompile(`[ăâđêôơưĂÂĐÊÔƠƯ\x{00C0}-\x{00FF}\x{1EA0}-\x{1EF9}]`)
	// These elements are filled in by dashboard.js, which has both languages.
	dynamic := regexp.MustCompile(`\bid="db-(clock-location|weather-status|timer-status|host-status|drive-name|fan-label|vps-status|weather-card|pomodoro|drive-bar)"`)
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
