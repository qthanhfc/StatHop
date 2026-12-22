package translation

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOutputCatalogRefreshAddsJapaneseAndKeepsOriginalSelected(t *testing.T) {
	const initial = `[
		{"code":"en","name":"English","targets":["en","vi"]},
		{"code":"vi","name":"Vietnamese","targets":["en","vi"]}
	]`
	const withJapanese = `[
		{"code":"ja","name":"Japanese","targets":["en","ja","vi"]},
		{"code":"vi","name":"Vietnamese","targets":["en","ja","vi"]},
		{"code":"en","name":"English","targets":["en","ja","ja","vi","unknown"]},
		{"code":"source-only","name":"Source only","targets":["en","source-only"]}
	]`
	var payload atomic.Value
	payload.Store(initial)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/languages" {
			t.Errorf("catalog request = %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(payload.Load().(string)))
	}))
	defer server.Close()

	var settings Settings
	if status := settings.Status(); status.Selected != Original || status.Online || len(status.Options) != 0 {
		t.Fatalf("initial status = %+v", status)
	}
	endpoint := server.URL + "/languages"
	if !settings.refresh(t.Context(), endpoint) || settings.refresh(t.Context(), endpoint) {
		t.Fatal("the initial catalog should only notify once")
	}
	if settings.Select("ja") {
		t.Fatal("selected Japanese before installing the model")
	}
	payload.Store(withJapanese)
	if !settings.refresh(t.Context(), endpoint) {
		t.Fatal("a new Japanese model should notify the desktop")
	}
	status := settings.Status()
	want := []LanguageOption{
		{Code: English, Name: "English", NameVI: "Tiếng Anh"},
		{Code: "ja", Name: "Japanese", NameVI: "Tiếng Nhật"},
		{Code: Vietnamese, Name: "Vietnamese", NameVI: "Tiếng Việt"},
	}
	if status.Selected != Original || !status.Online || !slices.Equal(status.Options, want) {
		t.Fatalf("updated status = %+v", status)
	}
	if !settings.Select("ja") || settings.Selected() != "ja" {
		t.Fatal("could not select the installed Japanese model")
	}
}

func TestOutputCatalogKeepsTheSelectionWhenServiceOrModelIsUnavailable(t *testing.T) {
	const available = `[
		{"code":"en","name":"English","targets":["en","ja"]},
		{"code":"ja","name":"Japanese","targets":["en","ja"]}
	]`
	var payload atomic.Value
	payload.Store(available)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := payload.Load().(string)
		if body == "offline" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(body))
	}))
	defer server.Close()

	var settings Settings
	endpoint := server.URL + "/languages"
	settings.refresh(t.Context(), endpoint)
	if !settings.Select("ja") {
		t.Fatal("could not select Japanese")
	}
	payload.Store("offline")
	settings.refresh(t.Context(), endpoint)
	status := settings.Status()
	if status.Online || status.Selected != "ja" || len(status.Options) != 2 {
		t.Fatalf("status during restart = %+v", status)
	}

	payload.Store(`[{"code":"en","name":"English","targets":["en"]}]`)
	settings.refresh(t.Context(), endpoint)
	status = settings.Status()
	if !status.Online || status.Selected != "ja" || len(status.Options) != 1 ||
		!status.Options[0].Unavailable || settings.Select("ja") {
		t.Fatalf("status with the selected model missing = %+v", status)
	}

	payload.Store(available)
	settings.refresh(t.Context(), endpoint)
	status = settings.Status()
	if status.Selected != "ja" || len(status.Options) != 2 ||
		slices.ContainsFunc(status.Options, func(option LanguageOption) bool { return option.Unavailable }) {
		t.Fatalf("status after restoring the model = %+v", status)
	}
	settings.Select(Original)
	if settings.Selected() != Original {
		t.Fatal("could not select Original")
	}
}

func TestRestoredOutputWaitsForItsModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[{"code":"en","name":"English","targets":["ja"]},{"code":"ja","name":"Japanese","targets":["en"]}]`))
	}))
	defer server.Close()
	var settings Settings
	for _, invalid := range []Language{"", "auto", Original, " ja"} {
		settings.Restore(LanguageOption{Code: invalid})
		if settings.Selected() != Original || settings.Choice() != (LanguageOption{}) {
			t.Fatalf("restored invalid code %q", invalid)
		}
	}
	settings.Restore(LanguageOption{Code: "ja", Unavailable: true})
	if status := settings.Status(); status.Selected != "ja" || len(status.Options) != 1 || !status.Options[0].Unavailable || status.Options[0].Name != "ja" {
		t.Fatalf("status before the provider answers = %+v", status)
	}
	settings.refresh(t.Context(), server.URL+"/languages")
	if status := settings.Status(); status.Selected != "ja" || len(status.Options) != 2 || status.Options[1].Unavailable {
		t.Fatalf("status with the model installed = %+v", status)
	}
	if settings.Choice().Unavailable {
		t.Fatal("availability should not be saved")
	}
}

func TestCatalogKeepsProviderNamesForOtherLanguages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[
			{"code":"en","name":"English","targets":["en","pb"]},
			{"code":"pb","name":"Portuguese (Brazil)","targets":["en","pb"]}
		]`))
	}))
	defer server.Close()
	options, _, err := readOptions(t.Context(), server.URL+"/languages")
	if err != nil || !slices.ContainsFunc(options, func(option LanguageOption) bool {
		return option.Code == "pb" && strings.Contains(option.Label(false), "Portuguese")
	}) {
		t.Fatalf("catalog = %+v, %v", options, err)
	}
}
