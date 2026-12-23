package overview

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type WeatherPlace struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Region    string  `json:"admin1,omitempty"`
	Country   string  `json:"country,omitempty"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
}

type DashboardLocation struct {
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
}

func HanoiWeatherPlace() WeatherPlace {
	return WeatherPlace{ID: 1581130, Name: "Hà Nội", Country: "Việt Nam", Latitude: 21.03, Longitude: 105.85, Timezone: "Asia/Ho_Chi_Minh"}
}

func (place WeatherPlace) Valid() bool {
	if place.ID <= 0 || strings.TrimSpace(place.Name) == "" || len(place.Name) > 384 || len(place.Country) > 384 || len(place.Region) > 384 ||
		!(math.Abs(place.Latitude) <= 90 && math.Abs(place.Longitude) <= 180) || place.Timezone == "" || place.Timezone == "Local" {
		return false
	}
	_, err := time.LoadLocation(place.Timezone)
	return err == nil
}

func (place WeatherPlace) DashboardLocation() DashboardLocation {
	return DashboardLocation{Name: place.Name, Timezone: place.Timezone}
}

type PhoneWeather struct {
	Temperature *float64  `json:"temperature,omitempty"`
	High        *float64  `json:"high,omitempty"`
	Low         *float64  `json:"low,omitempty"`
	Humidity    *float64  `json:"humidity,omitempty"`
	Wind        *float64  `json:"wind,omitempty"`
	UV          *float64  `json:"uv,omitempty"`
	Code        *int      `json:"code,omitempty"`
	Updated     time.Time `json:"updated"`
	// Days is the forecast from today on, for the calendar page.
	Days []PhoneWeatherDay `json:"days,omitempty"`
}

type PhoneWeatherDay struct {
	Day  string   `json:"day"`
	High *float64 `json:"high,omitempty"`
	Low  *float64 `json:"low,omitempty"`
	Code *int     `json:"code,omitempty"`
}

var weatherClient = &http.Client{
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func SearchWeatherPlaces(ctx context.Context, name, language string) ([]WeatherPlace, error) {
	name = strings.TrimSpace(name)
	if count := utf8.RuneCountInString(name); count < 2 || count > 100 {
		return nil, errors.New("invalid place search")
	}
	query := url.Values{"name": {name}, "count": {"12"}, "language": {language}, "format": {"json"}}
	var result struct {
		Results []WeatherPlace `json:"results"`
	}
	err := readWeatherJSON(ctx, "https://geocoding-api.open-meteo.com/v1/search?"+query.Encode(), func(body io.Reader) error {
		return json.NewDecoder(body).Decode(&result)
	})
	if err != nil {
		return nil, err
	}
	var places []WeatherPlace
	for _, place := range result.Results {
		if place.Valid() {
			places = append(places, place)
		}
	}
	return places, nil
}

func ReadWeather(ctx context.Context, place WeatherPlace) (PhoneWeather, error) {
	if !place.Valid() {
		return PhoneWeather{}, errors.New("invalid weather place")
	}
	query := url.Values{
		"latitude": {strconv.FormatFloat(place.Latitude, 'f', -1, 64)}, "longitude": {strconv.FormatFloat(place.Longitude, 'f', -1, 64)},
		"current": {"temperature_2m,relative_humidity_2m,wind_speed_10m,weather_code,uv_index"},
		"daily":   {"temperature_2m_max,temperature_2m_min,weather_code"}, "timezone": {place.Timezone}, "timeformat": {"unixtime"}, "forecast_days": {"7"},
	}
	var sample PhoneWeather
	loc, _ := time.LoadLocation(place.Timezone)
	err := readWeatherJSON(ctx, "https://api.open-meteo.com/v1/forecast?"+query.Encode(), func(body io.Reader) error {
		var err error
		sample, err = decodeWeather(body, time.Now(), loc)
		return err
	})
	return sample, err
}

func readWeatherJSON(ctx context.Context, endpoint string, decode func(io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := weatherClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("weather unavailable")
	}
	return decode(io.LimitReader(resp.Body, 128<<10))
}

func decodeWeather(body io.Reader, now time.Time, loc *time.Location) (PhoneWeather, error) {
	var data struct {
		Current struct {
			Time        int64
			Temperature *float64 `json:"temperature_2m"`
			Humidity    *float64 `json:"relative_humidity_2m"`
			Wind        *float64 `json:"wind_speed_10m"`
			Code        *int     `json:"weather_code"`
			UV          *float64 `json:"uv_index"`
		}
		Daily struct {
			Time []int64
			High []*float64 `json:"temperature_2m_max"`
			Low  []*float64 `json:"temperature_2m_min"`
			Code []*int     `json:"weather_code"`
		}
	}
	if err := json.NewDecoder(body).Decode(&data); err != nil {
		return PhoneWeather{}, err
	}
	at := time.Unix(data.Current.Time, 0).UTC()
	if now.Sub(at) > 90*time.Minute || at.Sub(now) > 30*time.Minute || data.Current.Temperature == nil {
		return PhoneWeather{}, errors.New("weather sample is outdated")
	}
	w := PhoneWeather{Temperature: data.Current.Temperature, Humidity: data.Current.Humidity,
		Wind: data.Current.Wind, Code: data.Current.Code, UV: data.Current.UV, Updated: at}
	for i, day := range data.Daily.Time {
		if i >= len(data.Daily.High) || i >= len(data.Daily.Low) || i >= 16 {
			break
		}
		forecast := PhoneWeatherDay{Day: time.Unix(day, 0).In(loc).Format(time.DateOnly), High: data.Daily.High[i], Low: data.Daily.Low[i]}
		if i < len(data.Daily.Code) {
			forecast.Code = data.Daily.Code[i]
		}
		today := now.In(loc).Format(time.DateOnly)
		if forecast.Day == today {
			w.High, w.Low = forecast.High, forecast.Low
		}
		if forecast.Day >= today {
			w.Days = append(w.Days, forecast)
		}
	}
	return w, nil
}
