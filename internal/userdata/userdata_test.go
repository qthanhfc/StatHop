package userdata

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func place(t *testing.T) (settings, cache string) {
	t.Helper()
	settings, cache = t.TempDir(), t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, settings)
	}
	for _, key := range []string{"LOCALAPPDATA", "XDG_CACHE_HOME"} {
		t.Setenv(key, cache)
	}
	if root, err := os.UserConfigDir(); err != nil || root != settings {
		t.Skip("this system has a fixed settings folder")
	}
	return settings, cache
}

func write(t *testing.T, text string, path ...string) {
	t.Helper()
	file := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, want string, path ...string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	if got := string(data); got != want || want == "" && err == nil {
		t.Errorf("%s holds %q, want %q (%v)", filepath.Join(path...), got, want, err)
	}
}

func move(t *testing.T) {
	t.Helper()
	if err := Move(); err != nil {
		t.Fatal(err)
	}
}

func settle(t *testing.T) {
	t.Helper()
	if err := Settle(); err != nil {
		t.Fatal(err)
	}
}

func TestMoveBringsEverythingAlong(t *testing.T) {
	settings, cache := place(t)
	write(t, "phones", settings, before, "remembered-phones.json")
	write(t, "key", settings, before, "https", "192.168.1.2.json")
	write(t, "warm", settings, before, "hardware-sensors.json")
	write(t, "window", cache, before, "WebView2", "state")
	date := time.Now().Add(-90 * 24 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(settings, before, "remembered-phones.json"), date, date); err != nil {
		t.Fatal(err)
	}
	if dir, err := Settings(); err != nil || dir != filepath.Join(settings, before) {
		t.Fatal("until the move, the settings are in the old folder:", dir, err)
	}
	move(t)
	settle(t)
	if dir, err := Settings(); err != nil || dir != filepath.Join(settings, name) {
		t.Fatal(dir, err)
	}
	expect(t, "phones", settings, name, "remembered-phones.json")
	expect(t, "key", settings, name, "https", "192.168.1.2.json")
	expect(t, "window", cache, name, "WebView2", "state")
	expect(t, "phones", settings, before, "remembered-phones.json")
	info, err := os.Stat(filepath.Join(settings, name, "remembered-phones.json"))
	if err != nil || !info.ModTime().Equal(date) {
		t.Error("the copy has another date", info.ModTime(), date, err)
	}
	// A reader set up long ago goes on writing to the old folder.
	expect(t, "", settings, name, "hardware-sensors.json")
	if got := FromOthers("hardware-sensors.json"); got != filepath.Join(settings, before, "hardware-sensors.json") {
		t.Error(got)
	}
	write(t, "new reader", settings, name, "hardware-sensors.json")
	if got := FromOthers("hardware-sensors.json"); got != filepath.Join(settings, name, "hardware-sensors.json") {
		t.Error(got)
	}
	if entries, _ := os.ReadDir(settings); len(entries) != 2 {
		t.Error("the move left something behind", entries)
	}
}

func TestMoveHappensOnce(t *testing.T) {
	settings, _ := place(t)
	write(t, "old", settings, before, "preferences.json")
	move(t)
	settle(t)
	write(t, "new", settings, name, "preferences.json")
	write(t, "old version ran again", settings, before, "preferences.json")
	move(t)
	expect(t, "new", settings, name, "preferences.json")
}

func TestMoveStartsAgainAfterAnUpdateThatDidNotWork(t *testing.T) {
	settings, _ := place(t)
	write(t, "old", settings, before, "preferences.json")
	move(t) // The new version then crashes, and the old one comes back.
	write(t, "a month later", settings, before, "preferences.json")
	move(t)
	settle(t)
	expect(t, "a month later", settings, name, "preferences.json")
}

func TestMoveLeavesNewUsersAlone(t *testing.T) {
	settings, _ := place(t)
	move(t)
	settle(t)
	write(t, "new", settings, name, "preferences.json")
	write(t, "somebody tried an old version", settings, before, "preferences.json")
	move(t)
	expect(t, "new", settings, name, "preferences.json")
}
