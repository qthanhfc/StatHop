package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"syncvoice/internal/overview"
	ui "syncvoice/internal/receiver/web"
	"syncvoice/internal/winuser"
)

func TestSettingsChoicesReachThePhoneAndSurviveRestart(t *testing.T) {
	appData := t.TempDir()
	d := configDesktop(t, appData)
	if d.options != defaultOptions() || d.confirmsPairing() || d.phoneAppearance() != ui.DefaultAppearance() || d.locked {
		t.Fatalf("defaults = %+v", d.options)
	}
	for _, change := range [][2]string{
		{"timeZone", "Asia/Tokyo"}, {"hour12", "on"}, {"fahrenheit", "on"}, {"lunar", "off"}, {"tray", "off"}, {"hidePersonal", "on"}, {"confirmPair", "on"},
		{"backup", "off"}, {"background", "oled"}, {"accent", "violet"}, {"numberFont", "inter"}, {"density", "compact"}, {"radius", "0"},
	} {
		if !d.setOption(change[0], change[1]) {
			t.Fatal("refused", change)
		}
	}
	for _, change := range [][2]string{{"timeZone", "Mars/Base"}, {"hour12", "yes"}, {"lunar", "maybe"}, {"accent", "off"}, {"radius", "99"}, {"lockMinutes", "15"}, {"", "on"}, {"nextLifetime", "on"}} {
		before := d.options
		if d.setOption(change[0], change[1]) || d.options != before {
			t.Fatal("accepted", change)
		}
	}
	want := desktopOptions{HidePersonal: true, ConfirmPair: true, BackupOff: true, displayOptions: displayOptions{TimeZone: "Asia/Tokyo", Hour12: true,
		Fahrenheit: true, Lunar: "off", CloseQuits: true, Appearance: ui.Appearance{Background: "oled", Accent: "violet", NumberFont: "inter", Density: "compact"}}}
	for name, d := range map[string]*desktop{"running": d, "restarted": configDesktop(t, appData)} {
		if d.options != want {
			t.Errorf("%s: %+v", name, d.options)
		}
		view := d.phoneView(overview.PhoneDashboard{Host: overview.PhoneHost{Name: "MAY-CUA-AN"},
			AI:      overview.PhoneAI{Claude: overview.PhoneUsage{Plan: "Max"}},
			ExtraAI: []overview.PhoneExtraAI{{Name: "Key an@example.com"}}}, time.Now())
		if !view.Display.Hour12 || !view.Display.Fahrenheit || !view.Display.Private || view.Display.Lunar != "off" || view.Display.Timezone != "Asia/Tokyo" || view.Display.OffsetMinutes != nil {
			t.Errorf("%s: display = %+v", name, view.Display)
		}
		if view.Host.Name != "" || view.AI.Claude.Plan != "" || view.ExtraAI[0].Name != "Key •••" {
			t.Errorf("%s: personal information is still visible: %+v", name, view)
		}
		if !d.confirmsPairing() || d.phoneAppearance() != want.Appearance {
			t.Errorf("%s: the receiver did not get the choices", name)
		}
	}
	if !d.setOption("lunar", "auto") || d.options.Lunar != "" {
		t.Fatal("the automatic choice was not saved")
	}
	d.setOption("timeZone", overview.ClockSystem)
	if view := d.phoneView(overview.PhoneDashboard{}, time.Now()); view.Display.Timezone != "" || view.Display.OffsetMinutes == nil {
		t.Fatalf("system clock = %+v", view.Display)
	}
}

func TestDamagedOptionsFallBackOneByOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(path, []byte(`{"english":false,"timeZone":"x/y","hour12":true,"lockMinutes":7,"appearance":{"accent":"red","radius":900}}`), 0600); err != nil {
		t.Fatal(err)
	}
	d := &desktop{}
	d.restorePreferences(path)
	if d.english || !d.options.Hour12 || d.options.TimeZone != "" || d.options.LockMinutes != 0 || d.options.Appearance != ui.DefaultAppearance() || d.locked {
		t.Fatalf("%+v", d.options)
	}
	if err := os.WriteFile(path, []byte(`{"lockMinutes":15}`), 0600); err != nil {
		t.Fatal(err)
	}
	d.restorePreferences(path)
	if !d.locked {
		t.Fatal("restarting StatHop opened the locked window")
	}
}

func TestDailyBackupKeepsTwoWeeks(t *testing.T) {
	d := configDesktop(t, t.TempDir())
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	files := func() []string {
		found, _ := filepath.Glob(filepath.Join(escapeGlob(d.backupDir()), "*"))
		return found
	}
	if err := d.backupConfig(configBackupDir(), start); err != nil { // A copy made before an import.
		t.Fatal(err)
	}
	d.options.BackupOff = true
	d.tickBackup(start)
	if len(files()) != 1 {
		t.Fatal("a switched-off backup ran")
	}
	d.options.BackupOff = false
	for day := range 20 {
		for hour := range 5 {
			d.tickBackup(start.AddDate(0, 0, day).Add(time.Duration(hour) * time.Hour))
		}
	}
	found := files()
	if len(found) != autoBackupKeep+1 || filepath.Base(found[0]) != "stathop-auto-2026-12-07.json" || !strings.HasPrefix(filepath.Base(found[len(found)-1]), "stathop-config-") {
		t.Fatal(found)
	}
	if _, err := readConfig(found[3]); err != nil {
		t.Fatal(err)
	}
	if state := d.settingsState(); state.BackupLast == 0 || state.BackupFailed || state.BackupDir != configBackupDir() {
		t.Fatalf("%+v", state)
	}
	// A failure is shown and tried again an hour later.
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	d.options.BackupDir = blocked
	next := start.AddDate(0, 1, 0)
	d.tickBackup(next)
	if !d.settingsState().BackupFailed {
		t.Fatal("the failure is hidden")
	}
	d.options.BackupDir = filepath.Join(t.TempDir(), "new [folder]")
	d.tickBackup(next.Add(time.Minute))
	if d.settingsState().BackupFailed == false {
		t.Fatal("retried too early")
	}
	d.tickBackup(next.Add(autoBackupRetry))
	if d.settingsState().BackupFailed || len(files()) == 0 {
		t.Fatal("the backup did not recover")
	}
	d.findLastBackup()
	if d.autoBackup.last.IsZero() {
		t.Fatal("the last backup was not found")
	}
}

func TestSecretsAreCountedAndProtected(t *testing.T) {
	d := configDesktop(t, t.TempDir())
	sealed, err := winuser.Protect([]byte("key"))
	if err != nil {
		t.Skip("Windows data protection is not available here:", err)
	}
	d.dashboard.overview.additionalAI = []*additionalAIMonitor{{config: additionalAIConfig{Secret: sealed}}, {}}
	d.dashboard.overview.utilities.settings.CalendarLink = sealed
	if state := d.settingsState(); state.Secrets != 2 || !state.SecretsReady {
		t.Fatalf("%+v", state)
	}
}

func TestWinRTInterfaceIDs(t *testing.T) {
	for argument, want := range map[string]string{
		"b1": "{CDB5EFB3-5788-509D-9BE1-71CCB8A3362A}", // IAsyncOperation<bool>, from the Windows SDK.
		"enum(Windows.Security.Credentials.UI.UserConsentVerificationResult;i4)": "{FD596FFD-2318-558F-9DBE-D21DF43764A5}",
	} {
		if got := asyncOperationID(argument); !strings.EqualFold(got.String(), want) {
			t.Errorf("%s = %s", argument, got)
		}
	}
	if consentResultPromise != asyncOperationID("enum(Windows.Security.Credentials.UI.UserConsentVerificationResult;i4)") || consentStatics == (windows.GUID{}) {
		t.Error("the consent interface has another ID")
	}
	if idle := idleTime(); idle < 0 || idle > 50*24*time.Hour {
		t.Error("idle time", idle)
	}
}

// Every control on the Settings page must be one that Go accepts.
func TestSettingsPageMatchesTheOptions(t *testing.T) {
	page, err := studioAssets.ReadFile("studio/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "disabled") || strings.Contains(string(page), "planned") {
		t.Error("the page still has a control without a feature")
	}
	d := configDesktop(t, t.TempDir())
	seen := map[string]bool{}
	for _, tag := range regexp.MustCompile(`<(?:button|input|select)[^>]*data-option="[^"]*"[^>]*>`).FindAllString(string(page), -1) {
		attribute := func(name string) string {
			if match := regexp.MustCompile(` ` + name + `="([^"]*)"`).FindStringSubmatch(tag); match != nil {
				return match[1]
			}
			return ""
		}
		key := attribute("data-option")
		seen[key] = true
		values := []string{attribute("data-value")}
		switch {
		case attribute("type") == "checkbox":
			values = []string{"on", "off"}
		case attribute("type") == "range":
			values = []string{attribute("min"), attribute("max")}
		case strings.HasPrefix(tag, "<select"):
			_, list, _ := strings.Cut(string(page), tag)
			list, _, _ = strings.Cut(list, "</select>")
			values = nil
			for _, option := range regexp.MustCompile(`value="([^"]*)"`).FindAllStringSubmatch(list, -1) {
				values = append(values, option[1])
			}
		}
		if len(values) == 0 {
			t.Errorf("%s has no choices", key)
		}
		for _, value := range values {
			if !d.setOption(key, value) {
				t.Errorf("%s=%s is refused", key, value)
			}
		}
	}
	if len(seen) != 13 {
		t.Errorf("found %d options: %v", len(seen), seen)
	}
	_, list, _ := strings.Cut(string(page), `id="lock-after"`)
	list, _, _ = strings.Cut(list, "</select>")
	for _, minutes := range lockChoices {
		if !strings.Contains(list, `value="`+strconv.Itoa(minutes)+`"`) {
			t.Error("missing lock choice", minutes)
		}
	}
}
