package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"syncvoice/internal/overview"
)

func TestWeatherLocationPersistsAndOnlyPublishesLabelAndTimezone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weather.json")
	if got := readWeatherPlace(path); got != overview.HanoiWeatherPlace() {
		t.Fatalf("first launch location = %+v", got)
	}
	place := overview.WeatherPlace{ID: 5128581, Name: "New York", Country: "United States", Latitude: 40.71, Longitude: -74.01, Timezone: "America/New_York"}
	if err := writeOverviewJSON(path, place); err != nil {
		t.Fatal(err)
	}
	if got := readWeatherPlace(path); got != place {
		t.Fatalf("saved location = %+v", got)
	}
	location := place.DashboardLocation()
	payload, err := json.Marshal(overview.PhoneDashboard{Location: &location})
	if err != nil || strings.Contains(string(payload), "latitude") || strings.Contains(string(payload), "longitude") {
		t.Fatal("the phone only needs the chosen name and time zone")
	}
	place.Timezone = "Bad/Timezone"
	if err := writeOverviewJSON(path, place); err != nil {
		t.Fatal(err)
	}
	if readWeatherPlace(path) != overview.HanoiWeatherPlace() {
		t.Fatal("invalid preferences should use Hanoi")
	}
}
