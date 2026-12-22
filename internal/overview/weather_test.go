package overview

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWeatherUsesLocalDayAcrossUTCAndDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 7, 1, 2, 30, 0, 0, time.UTC)
	localMidnight := time.Date(2026, 6, 30, 0, 0, 0, 0, loc)
	input := fmt.Sprintf(`{"current":{"time":%d,"temperature_2m":24,"uv_index":0},
"daily":{"time":[%d,%d],"temperature_2m_max":[28,30],"temperature_2m_min":[14,22]}}`,
		now.Unix(), localMidnight.Unix(), localMidnight.AddDate(0, 0, 1).Unix())
	got, err := decodeWeather(strings.NewReader(input), now, loc)
	if err != nil || !got.Updated.Equal(now) || got.High == nil || *got.High != 28 || got.Low == nil || *got.Low != 14 || got.UV == nil || *got.UV != 0 {
		t.Fatalf("wrong regional weather: %+v, %v", got, err)
	}
	if _, err := decodeWeather(strings.NewReader(input), now.Add(2*time.Hour), loc); err == nil {
		t.Fatal("outdated weather should be rejected")
	}
}
