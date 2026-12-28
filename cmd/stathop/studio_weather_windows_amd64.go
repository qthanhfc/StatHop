package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"stathop/internal/overview"
	"stathop/internal/userdata"
)

type studioWeatherSearch struct {
	Request  uint64
	Busy     bool
	Failed   bool
	Places   []overview.WeatherPlace
	revision uint64
	cancel   context.CancelFunc
}

func weatherPlacePath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "weather-place.json")
	}
	return ""
}

func readWeatherPlace(file string) overview.WeatherPlace {
	var place overview.WeatherPlace
	if data, err := os.ReadFile(file); err == nil && len(data) <= 4096 && json.Unmarshal(data, &place) == nil && place.Valid() {
		return place
	}
	return overview.HanoiWeatherPlace()
}

func (d *desktop) refreshWeather(now time.Time, manual bool) {
	o := &d.dashboard.overview
	if o.ctx == nil || o.ctx.Err() != nil || o.weatherCancel != nil || !manual && now.Sub(o.weatherRead) < 10*time.Minute {
		return
	}
	ctx, cancel := context.WithCancel(o.ctx)
	o.weatherCancel, o.weatherRead = cancel, now
	place, revision := o.weatherPlace, o.weatherRevision
	go func() {
		defer cancel()
		weather, err := overview.ReadWeather(ctx, place)
		d.onUI(func() {
			if revision != o.weatherRevision {
				return
			}
			finished := time.Now()
			o.weatherCancel = nil
			if err == nil {
				o.weather = &weather
			} else {
				o.weatherRead = finished.Add(-9 * time.Minute)
			}
			d.recordSourceRead("weather", err == nil, finished)
			d.publishPhoneDashboard(finished, o.supplementalAI)
			d.studio.refresh()
		})
	}()
}

func (d *desktop) setWeatherPlace(place overview.WeatherPlace) error {
	o := &d.dashboard.overview
	if err := writeOverviewJSON(weatherPlacePath(), place); err != nil {
		return err
	}
	if o.weatherCancel != nil {
		o.weatherCancel()
	}
	o.weatherRevision++
	o.weatherPlace, o.weather, o.weatherCancel = place, nil, nil
	delete(o.sourceReads, "weather")
	return nil
}

func (s *studioView) weatherAction(r studioAction) {
	d := s.owner
	o := &d.dashboard.overview
	switch r.Action {
	case "weather-search":
		query := strings.TrimSpace(r.Value)
		if o.ctx == nil || utf8.RuneCountInString(query) < 2 || utf8.RuneCountInString(query) > 100 {
			return
		}
		if s.weatherSearch.cancel != nil {
			s.weatherSearch.cancel()
		}
		ctx, cancel := context.WithCancel(o.ctx)
		revision := s.weatherSearch.revision + 1
		s.weatherSearch = studioWeatherSearch{Request: r.ID, Busy: true, cancel: cancel, revision: revision}
		language := d.text("vi", "en")
		go func() {
			defer cancel()
			places, err := overview.SearchWeatherPlaces(ctx, query, language)
			if ctx.Err() != nil {
				return
			}
			d.onUI(func() {
				if s.weatherSearch.revision != revision {
					return
				}
				s.weatherSearch = studioWeatherSearch{Request: r.ID, Places: places, Failed: err != nil, revision: revision}
				s.refresh()
			})
		}()
	case "weather-save", "weather-default":
		s.weatherNotice = ""
		s.previous = ""
		place := overview.HanoiWeatherPlace()
		if r.Action == "weather-save" {
			index := slices.IndexFunc(s.weatherSearch.Places, func(p overview.WeatherPlace) bool { return uint64(p.ID) == r.ID })
			if index < 0 || s.weatherSearch.Busy {
				return
			}
			place = s.weatherSearch.Places[index]
		}
		if place != o.weatherPlace {
			if err := d.setWeatherPlace(place); err != nil {
				s.weatherNotice = d.text("Không lưu được khu vực thời tiết.", "Could not save the weather location.")
				return
			}
			d.publishPhoneDashboard(time.Now(), o.supplementalAI)
		}
		s.weatherSaved++
		d.refreshWeather(time.Now(), true)
	}
}
