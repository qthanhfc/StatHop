package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"syncvoice/internal/applog"
)

func TestDesktopLogOnlyRecordsSourceChanges(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	d := &desktop{}
	d.logSource("weather", true, nil) // Safe before the log is open.
	d.openLog(dir)
	for range 3 {
		d.logSource("calendar", false, errors.New(`Get "https://calendar.example/secret.ics": timeout`))
	}
	d.logSource("calendar", true, nil)
	d.logSource("weather", true, nil)
	d.closeLog()
	data, err := os.ReadFile(filepath.Join(dir, applog.FileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "source unavailable") != 1 || strings.Count(text, "source available") != 1 ||
		!strings.Contains(text, "StatHop started") || !strings.Contains(text, "StatHop closed") || strings.Contains(text, "secret.ics") {
		t.Fatal(text)
	}
	if _, err := os.Stat(filepath.Join(dir, applog.CrashName)); err != nil {
		t.Fatal(err)
	}
}
