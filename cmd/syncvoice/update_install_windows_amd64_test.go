package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"syncvoice/internal/updates"
)

const updateTestMode = "STATHOP_UPDATE_TEST"

// The test program also plays the new version that startUpdated launches.
func init() {
	mode := os.Getenv(updateTestMode)
	launch := readLaunchOptions(os.Args[1:])
	if mode == "" || launch.updated == "" {
		return
	}
	switch mode {
	case "works":
		if signalUpdated(launch.updated) == nil {
			time.Sleep(time.Minute)
		}
		os.Exit(1) // Too late to count.
	case "silent":
		time.Sleep(time.Minute)
	case "crashes":
		panic("broken version")
	}
	os.Exit(0)
}

func TestNewVersionMustWork(t *testing.T) {
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode    string
		timeout time.Duration
		works   bool
	}{
		{"works", time.Minute, true},
		{"closed", time.Minute, true},
		{"silent", 500 * time.Millisecond, true}, // still runs, only slow
		{"crashes", time.Minute, false},
	} {
		t.Setenv(updateTestMode, tc.mode)
		command := startProgram(program)
		if err := startUpdated(command, tc.timeout); (err == nil) != tc.works {
			t.Errorf("%s: %v", tc.mode, err)
		}
		stopProgram(t, command.Process)
	}
	if err := startUpdated(startProgram(program+".missing"), time.Second); err == nil {
		t.Error("a missing program works")
	}
}

// stopProgram waits for the end too. Windows cannot delete a program that still
// runs, so go test would fail while it cleans up.
func stopProgram(t *testing.T, process *os.Process) {
	t.Helper()
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(process.Pid))
	if err != nil {
		return // It has already ended.
	}
	defer windows.CloseHandle(handle)
	_ = windows.TerminateProcess(handle, 1)
	if result, err := windows.WaitForSingleObject(handle, 30_000); err != nil || result != windows.WAIT_OBJECT_0 {
		t.Errorf("the started program still runs: %v, %v", result, err)
	}
}

func TestReadLaunchOptions(t *testing.T) {
	event := updateEventPrefix + "ABC"
	for _, tc := range []struct {
		arguments []string
		want      launchOptions
	}{
		{nil, launchOptions{}},
		{[]string{"--background"}, launchOptions{background: true}},
		{[]string{"--background", "x"}, launchOptions{}},
		{[]string{"--update-failed"}, launchOptions{updateFailed: true}},
		{[]string{"--updated=" + event}, launchOptions{updated: event}},
		{[]string{"--updated=Global\\Other"}, launchOptions{}},
	} {
		if got := readLaunchOptions(tc.arguments); got != tc.want {
			t.Errorf("%q = %+v", tc.arguments, got)
		}
	}
}

func TestUpdateCheckRunsDaily(t *testing.T) {
	last := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		after time.Duration
		state updates.State
		want  bool
	}{
		{time.Hour, updates.Current, false},
		{24 * time.Hour, updates.Current, true},
		{25 * time.Hour, updates.Available, true},
		{time.Hour, updates.Unavailable, false},
		{4 * time.Hour, updates.Unavailable, true},
		{-time.Hour, updates.Current, true}, // The clock was set back.
		{48 * time.Hour, updates.Development, false},
	} {
		if got := updateDue(last.Add(tc.after), last, tc.state); got != tc.want {
			t.Errorf("%s after %s = %v", tc.state, tc.after, got)
		}
	}
}

func TestStudioShowsUpdateProgress(t *testing.T) {
	d := desktop{}
	d.studio.owner = &d
	d.studio.page = "settings"
	show := func() studioState {
		var state studioState
		d.studio.desktopState(&state)
		return state
	}
	d.updateView.state = updates.Status{State: updates.Current, CurrentVersion: "v1.0.0"}
	if s := show(); s.UpdateAvailable || s.UpdateInstall {
		t.Error("an update is offered without a new version")
	}
	d.updateView.state = updates.Status{State: updates.Available, CurrentVersion: "v1.0.0", LatestVersion: "v1.1.0"}
	if s := show(); !s.UpdateAvailable || s.UpdateInstall || !strings.Contains(s.UpdateText, "v1.1.0") {
		t.Errorf("unsigned version: %+v", s.UpdateText)
	}
	d.updateView.state.Package = &updates.Package{Tag: "v1.1.0"}
	if s := show(); !s.UpdateInstall || s.Updating || !strings.Contains(s.UpdateText, "tự mở lại") {
		t.Errorf("signed version: %+v", s.UpdateText)
	}
	d.updateView.installing, d.updateView.percent = true, 43
	d.studio.page = "devices" // The sidebar shows it on every page.
	if s := show(); !s.Updating || s.UpdatePercent != 43 || s.UpdateVersion != "v1.1.0" || !strings.Contains(s.UpdateText, "43%") {
		t.Errorf("downloading: %+v", s.UpdateText)
	}
	d.updateView.installing, d.updateView.problem = false, "problem"
	if s := show(); s.Updating || !s.UpdateInstall || !s.UpdateProblem || s.UpdateBlocked || s.UpdateText != "problem" {
		t.Errorf("after a problem: %+v", s.UpdateText)
	}
}
