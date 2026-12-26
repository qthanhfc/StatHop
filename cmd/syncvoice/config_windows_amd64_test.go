package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"syncvoice/internal/imagestore"
	"syncvoice/internal/market"
	"syncvoice/internal/overview"
	"syncvoice/internal/receiver"
	"syncvoice/internal/translation"
)

// configDesktop loads the same files as the app, from its own AppData folder.
func configDesktop(t *testing.T, appData string) *desktop {
	t.Helper()
	t.Setenv("AppData", appData)
	d := &desktop{nextLifetime: receiver.SessionLifetime, images: imagestore.OpenSettings(filepath.Join(appData, "received")),
		mediaApps: openWindowsMediaSettings(), remote: readRemoteSettings(remoteSettingsPath())}
	d.restorePreferences(desktopPreferencesPath())
	d.studio.owner = d
	d.studio.loadLayouts()
	d.studio.alerts.load()
	if err := d.agenda.load(agendaPath()); err != nil {
		t.Fatal(err)
	}
	o := &d.dashboard.overview
	o.weatherPlace = readWeatherPlace(weatherPlacePath())
	d.setupMarket()
	o.utilities.settings = readUtilitySettings(utilitySettingsPath())
	o.additionalAI = loadAdditionalAI(additionalAIPath())
	o.vpsFleet.load(overviewVPSFleetPath())
	o.vps.settings = readOverviewVPSSettings(overviewVPSPath())
	return d
}

func sampleConfigDesktop(t *testing.T) *desktop {
	t.Helper()
	d := configDesktop(t, t.TempDir())
	o := &d.dashboard.overview
	d.english, d.nextLifetime = true, 24*time.Hour
	d.output.Restore(translation.LanguageOption{Code: "ja", Name: "Japanese"})
	if err := d.images.SetPolicy(imagestore.Policy{ReserveMiB: 512, SessionMiB: 2048, KeepChatImages: true}); err != nil {
		t.Fatal(err)
	}
	d.remote.IdleMinutes, d.remote.Trackpad.Speed, d.remote.MediaDevice = 30, 1.5, "device-on-this-pc"
	d.remote.System = map[receiver.MediaAction]bool{receiver.MediaSystemLock: true}
	if err := d.mediaApps.save([]windowsMediaApp{
		{Name: "Trình soạn thảo", ParsingName: `C:\Tools\editor.exe`, Arguments: "--private-argument"},
		{Name: "Trang nhóm", ParsingName: "stathop:0123456789abcdef0123456789abcdef", Kind: "website", Target: "https://team.example/"},
		{Name: "Chép", ParsingName: "stathop:fedcba98765432100123456789abcdef", Kind: "keys", Target: "copy", Confirm: true},
	}); err != nil {
		t.Fatal(err)
	}
	layout := overview.DefaultDashboardLayout()
	layout.Minutes, layout.HideExtra = 45, []string{"ci"}
	if err := d.studio.importLayouts(studioLayoutFile{Drafts: map[string]overview.DashboardLayout{"work": layout}}); err != nil {
		t.Fatal(err)
	}
	d.studio.alerts.file.Rules = append(d.studio.alerts.file.Rules, overview.AlertRule{ID: "vps-two", Kind: overview.AlertVPSCPU, Target: "server-two", Threshold: 70, Enabled: true})
	d.studio.alerts.file.History = []alertEntry{{ID: "disk-c", Name: "Lịch sử riêng"}}
	o.weatherPlace = overview.WeatherPlace{ID: 5, Name: "Đà Nẵng", Latitude: 16, Longitude: 108, Timezone: "Asia/Ho_Chi_Minh"}
	if err := o.market.Replace(market.Settings{RedUp: true, Symbols: []string{"SOLUSDT", "BTCUSDT"}}); err != nil {
		t.Fatal(err)
	}
	o.utilities.settings = utilitySettings{CalendarLink: []byte("protected-calendar"), Repo: "owner/repo", Branch: "main"}
	for _, c := range []overview.AgendaChange{{Action: "reminder_save", Title: "Gửi báo giá", Date: "2099-01-05", Time: "16:30"},
		{Action: "countdown_save", Title: "Khai trương", Date: "2099-02-01"}, {Action: "lead", Minutes: 30}} {
		if err := d.agenda.change(c); err != nil {
			t.Fatal(err)
		}
	}
	o.vps.settings = overviewVPSSettings{Label: "Chính", Enabled: true, Connection: overview.VPSConnection{SSHHost: "me@one.example", SSHPort: 22, PrometheusPort: 9090}}
	o.vpsFleet.extra = []*additionalVPS{{id: "server-two", overviewVPSMonitor: overviewVPSMonitor{settings: overviewVPSSettings{Label: "Hai", Enabled: true, Connection: overview.VPSConnection{SSHHost: "two.example", SSHPort: 22, PrometheusPort: 9090}}}}}
	o.additionalAI = []*additionalAIMonitor{
		{config: additionalAIConfig{ID: 1, Name: "OpenRouter", Kind: overview.AISourceOpenRouter, Secret: []byte("protected-openrouter")}},
		{config: additionalAIConfig{ID: 2, Name: "Nội bộ", Kind: overview.AISourceAPI, Source: "https://usage.example/v1", Secret: []byte("protected-api")}},
		{config: additionalAIConfig{ID: 3, Name: "Tệp", Kind: overview.AISourceFile, Source: `C:\private\usage.json`}},
	}
	return d
}

func TestConfigMovesToAnotherPCWithoutSecrets(t *testing.T) {
	source := sampleConfigDesktop(t)
	now := time.Now()
	source.options.Hour12, source.options.TimeZone, source.options.Appearance.Accent = true, "Asia/Tokyo", "teal"
	source.options.HidePersonal, source.options.BackupDir = true, `E:\private`
	path := filepath.Join(t.TempDir(), "StatHop.json")
	if err := writeConfig(path, source.exportConfig(now)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"protected-", "cHJvdGVjdGVk", "editor.exe", "private-argument", "private", "device-on-this-pc", "Lịch sử riêng", "received"} {
		if strings.Contains(string(data), private) {
			t.Errorf("the exported file contains %q", private)
		}
	}
	config, err := readConfig(path)
	if err != nil {
		t.Fatal(err)
	}

	appData := t.TempDir()
	target := configDesktop(t, appData)
	target.remote.MediaDevice = "speaker-here"
	target.english = false
	target.options.ConfirmPair, target.options.LockMinutes, target.options.BackupDir = true, 15, `D:\backup`
	ownApp := windowsMediaApp{Name: "Máy tính", ParsingName: `C:\Windows\System32\calc.exe`}
	if err := target.mediaApps.save([]windowsMediaApp{ownApp, {Name: "Cũ", ParsingName: "stathop:aa", Kind: "keys", Target: "paste"}}); err != nil {
		t.Fatal(err)
	}
	target.dashboard.overview.utilities.settings.CalendarFile = `C:\calendar.ics`
	ownAI := &additionalAIMonitor{config: additionalAIConfig{ID: 9, Name: "Nội bộ", Kind: overview.AISourceAPI, Source: "https://usage.example/v1", Secret: []byte("key-here")}}
	target.dashboard.overview.additionalAI = []*additionalAIMonitor{ownAI}
	if err := target.backupConfig(configBackupDir(), now); err != nil {
		t.Fatal(err)
	}
	result := target.applyConfig(config, now)
	if len(result.failed) != 0 || !slices.Equal(result.needKeys, []string{"OpenRouter"}) {
		t.Fatalf("result = %+v", result)
	}

	// Reload from disk, as after a restart.
	for name, d := range map[string]*desktop{"running": target, "restarted": configDesktop(t, appData)} {
		o := &d.dashboard.overview
		if !d.english || d.nextLifetime != 24*time.Hour || d.output.Selected() != "ja" {
			t.Errorf("%s: preferences were not imported", name)
		}
		if got := d.options; got.displayOptions != source.options.displayOptions || got.HidePersonal || !got.ConfirmPair || got.LockMinutes != 15 || got.BackupDir != `D:\backup` {
			t.Errorf("%s: options = %+v", name, got)
		}
		if d.images.Policy() != source.images.Policy() || d.images.Folder().Path != filepath.Join(appData, "received") {
			t.Errorf("%s: limits = %+v, folder %s", name, d.images.Policy(), d.images.Folder().Path)
		}
		if d.remote.IdleMinutes != 30 || d.remote.Trackpad.Speed != 1.5 || d.remote.MediaDevice != "speaker-here" || !d.remote.System[receiver.MediaSystemLock] {
			t.Errorf("%s: remote = %+v", name, d.remote)
		}
		if m := o.market.Settings(); !m.RedUp || !slices.Equal(m.Symbols, []string{"SOLUSDT", "BTCUSDT"}) {
			t.Errorf("%s: market = %+v", name, m)
		}
		if a := d.agenda.snapshot(); len(a.Reminders) != 1 || a.Reminders[0].Title != "Gửi báo giá" || len(a.Countdowns) != 1 || a.Lead != 30 {
			t.Errorf("%s: agenda = %+v", name, a)
		}
		var names []string
		for _, app := range d.mediaApps.selected {
			names = append(names, app.Name)
		}
		if strings.Join(names, ",") != "Máy tính,Trang nhóm,Chép" || !d.mediaApps.selected[2].Confirm {
			t.Errorf("%s: shortcuts = %v", name, names)
		}
		if !reflect.DeepEqual(d.studio.layouts.Drafts, source.studio.layouts.Drafts) {
			t.Errorf("%s: layouts = %+v", name, d.studio.layouts.Drafts)
		}
		if len(d.studio.alerts.file.Rules) != 3 || len(d.studio.alerts.file.History) != 0 {
			t.Errorf("%s: alerts = %+v", name, d.studio.alerts.file)
		}
		if o.weatherPlace.Name != "Đà Nẵng" || o.utilities.settings.Repo != "owner/repo" || o.utilities.settings.Branch != "main" || o.utilities.settings.CalendarFile != `C:\calendar.ics` {
			t.Errorf("%s: sources = %+v %+v", name, o.weatherPlace, o.utilities.settings)
		}
		if o.vps.settings != source.dashboard.overview.vps.settings || len(o.vpsFleet.extra) != 1 || o.vpsFleet.extra[0].id != "server-two" || o.vpsFleet.extra[0].settings.Label != "Hai" {
			t.Errorf("%s: VPS = %+v %+v", name, o.vps.settings, o.vpsFleet.extra)
		}
		if len(o.additionalAI) != 1 || string(o.additionalAI[0].config.Secret) != "key-here" || o.additionalAI[0].config.ID != 9 {
			t.Errorf("%s: an existing key was not kept", name)
		}
	}

	// The backup restores what the import replaced.
	backups, _ := filepath.Glob(filepath.Join(appData, "SyncVoice", "backups", "*.json"))
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	previous, err := readConfig(backups[0])
	if err != nil {
		t.Fatal(err)
	}
	if result := target.applyConfig(previous, now); len(result.failed) != 0 {
		t.Fatal(result.failed)
	}
	if target.english || target.output.Selected() != translation.Original || target.dashboard.overview.vps.settings.Enabled || len(target.dashboard.overview.vpsFleet.extra) != 0 {
		t.Fatal("the backup did not restore the previous settings")
	}
}

func TestConfigRejectsUnsafeOrInvalidFiles(t *testing.T) {
	d := sampleConfigDesktop(t)
	base, err := json.Marshal(d.exportConfig(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseConfig(base); err != nil {
		t.Fatal(err)
	}
	change := func(path string, value any) []byte {
		var root map[string]any
		if err := json.Unmarshal(base, &root); err != nil {
			t.Fatal(err)
		}
		keys := strings.Split(path, ".")
		node := root
		for _, key := range keys[:len(keys)-1] {
			node = node[key].(map[string]any)
		}
		node[keys[len(keys)-1]] = value
		data, _ := json.Marshal(root)
		return data
	}
	for name, data := range map[string][]byte{
		"empty":            nil,
		"other JSON":       []byte(`{"format":"something"}`),
		"newer version":    change("version", 2),
		"session length":   change("preferences.sessionHours", 900),
		"clock zone":       change("display.timeZone", "../../etc/passwd"),
		"accent":           change("display.appearance.accent", "red;}"),
		"limits":           change("limits.SessionMiB", -1),
		"idle":             change("remote.idleMinutes", 3),
		"trackpad":         change("remote.trackpad.speed", 99),
		"unknown action":   change("remote.system", map[string]any{"system_format_disk": true}),
		"program":          change("shortcuts", []any{map[string]any{"name": "x", "kind": "app", "parsingName": `stathop:x`, "target": `C:\evil.exe`}}),
		"program path":     change("shortcuts", []any{map[string]any{"name": "x", "parsingName": `C:\evil.exe`}}),
		"arguments":        change("shortcuts", []any{map[string]any{"name": "x", "kind": "keys", "parsingName": "stathop:x", "target": "copy", "arguments": "/c"}}),
		"script link":      change("shortcuts", []any{map[string]any{"name": "x", "kind": "website", "parsingName": "stathop:x", "target": "file:///c:/evil.exe"}}),
		"overlapping grid": change("layouts.drafts", map[string]any{"work": map[string]any{"widgets": []any{}}}),
		"alert":            change("alerts.start", 5000),
		"weather":          change("weather.latitude", 300),
		"repository":       change("github.repo", "https://evil.example/x"),
		"SSH option":       change("vps.primary.connection.sshHost", "-oProxyCommand=calc"),
		"duplicate server": change("vps.extra", []any{map[string]any{"id": "primary", "connection": map[string]any{"sshHost": "a", "sshPort": 22, "prometheusPort": 9090}}}),
		"plain HTTP AI":    change("ai", []any{map[string]any{"name": "x", "kind": "api", "source": "http://evil.example"}}),
		"AI file":          change("ai", []any{map[string]any{"name": "x", "kind": "file", "source": `C:\a.json`}}),
		"too large":        append(slices.Clone(base), make([]byte, configLimit)...),
	} {
		if _, err := parseConfig(data); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// A file with a single section changes only that section.
	only, err := parseConfig([]byte(`{"format":"stathop-config","version":1,"github":{"repo":"a/b"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if result := d.applyConfig(only, time.Now()); len(result.failed) != 0 || d.dashboard.overview.utilities.settings.Repo != "a/b" || !d.english || len(d.dashboard.overview.vpsFleet.extra) != 1 {
		t.Fatal("a partial file changed other settings", result.failed)
	}
}

func TestConfigBackupsAreLimited(t *testing.T) {
	d := configDesktop(t, t.TempDir())
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	for i := range configBackups + 3 {
		if err := d.backupConfig(configBackupDir(), start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(configBackupDir(), "*"))
	if len(files) != configBackups || !strings.Contains(files[0], "090300") {
		t.Fatal(files)
	}
}
