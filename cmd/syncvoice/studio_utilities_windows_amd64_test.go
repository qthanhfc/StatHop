package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"syncvoice/internal/overview"
	"syncvoice/internal/winuser"
)

func TestUtilitySettingsKeepCalendarLinkProtected(t *testing.T) {
	const secret = "https://calendar.example/private/test-token.ics"
	link, err := winuser.Protect([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "utilities.json")
	want := utilitySettings{CalendarLink: link, Repo: "octo/checks", Branch: "feature/ci"}
	if err := writeOverviewJSON(file, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || bytes.Contains(data, []byte("test-token")) {
		t.Fatal("calendar link was not kept private in the settings file")
	}
	got := readUtilitySettings(file)
	plain, err := winuser.Unprotect(got.CalendarLink)
	if err != nil || string(plain) != secret || got.Repo != want.Repo || got.Branch != want.Branch {
		t.Fatal("stored sources did not restore correctly")
	}
}

func TestUtilityCheckReportsStaleDataAfterFailure(t *testing.T) {
	now := time.Now()
	read := utilityRead[[]overview.GitHubRun]{updated: now.Add(-time.Minute), started: now, err: overview.ErrSourceRead,
		data: []overview.GitHubRun{{ID: 42}}}
	if read.status(now) != "stale" || read.data[0].ID != 42 {
		t.Fatal("failure should preserve and identify the previous reading")
	}
	read.reset()
	if read.status(now) != "waiting" || len(read.data) != 0 || read.revision != 1 {
		t.Fatal("a different source must start without the old reading")
	}
}
