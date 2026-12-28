package adblock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDNSFilterStaysOffOnANewPC(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	for _, start := range []string{"first", "second"} {
		f := OpenWindowsFilter()
		if state := f.State(); state.Automatic || state.Problem != nil {
			t.Fatalf("%s start: %+v", start, state)
		}
		f.Close()
		// StatHop writes its log after it has opened the filter.
		if err := os.MkdirAll(filepath.Join(root, "StatHop", "logs"), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDNSFilterKeepsStartingWhereItDidBefore(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	if err := os.MkdirAll(filepath.Join(root, "StatHop", "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, start := range []string{"first", "second"} {
		f := OpenWindowsFilter()
		if !f.State().Automatic {
			t.Fatalf("the %s start after the update turned the filter off", start)
		}
		f.Close()
	}
}

func TestDNSPreferenceSurvivesReopeningAndShutdown(t *testing.T) {
	f := openWithInvalidAllowlist(t)
	if !f.State().Automatic {
		t.Fatal("a PC that used StatHop before lost its automatic filtering")
	}
	if err := f.enable(context.Background(), 0, false); err == nil {
		t.Fatal("default startup did not attempt to use the saved allowlist")
	}
	if err := f.Disable(0); err != nil {
		t.Fatal(err)
	}
	f.Close()

	reopened := OpenWindowsFilter()
	defer reopened.Close()
	if reopened.State().Automatic {
		t.Fatal("opening a new instance ignored the user's choice to turn off filtering")
	}
	if err := reopened.enable(context.Background(), 0, false); err != nil {
		t.Fatalf("automatic startup tried to turn filtering back on: %v", err)
	}
	if err := reopened.Enable(0); err == nil {
		t.Fatal("the invalid allowlist should stop activation before Windows DNS is changed")
	}
	if !reopened.State().Automatic {
		t.Fatal("explicitly turning the filter on did not restore automatic startup")
	}
	if err := reopened.Shutdown(0); err != nil {
		t.Fatal(err)
	}
	if next := OpenWindowsFilter(); !next.State().Automatic {
		t.Fatal("quitting SyncVoice should keep the automatic startup setting")
	}
}

func TestAutomaticDNSRetriesNetworkButNotElevation(t *testing.T) {
	f := openWithInvalidAllowlist(t)
	defer f.Close()
	f.problem = windows.ERROR_CANCELLED
	if err := f.enable(context.Background(), 0, false); err != nil {
		t.Fatalf("automatic startup retried after elevation was declined: %v", err)
	}
	if !errors.Is(f.State().Problem, windows.ERROR_CANCELLED) {
		t.Fatal("the declined elevation state should remain visible for a manual retry")
	}

	f.problem = errDNSNetwork
	if !f.State().WaitingForNetwork {
		t.Fatal("a missing DNS server should show that SyncVoice is waiting for the network")
	}
	if err := f.enable(context.Background(), 0, false); err == nil {
		t.Fatal("automatic startup did not retry after a network problem")
	}
}

func openWithInvalidAllowlist(t *testing.T) *WindowsFilter {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	// A bad saved allowlist lets tests observe an activation attempt before
	// it can inspect or modify this machine's DNS configuration.
	path := filepath.Join(root, "StatHop", "dns-allowlist.txt")
	if err := saveDNSSetting(path, "https://example.com"); err != nil {
		t.Fatal(err)
	}
	f := OpenWindowsFilter()
	if f.loadErr == nil {
		t.Fatal("accepted an invalid DNS allowlist")
	}
	return f
}

func TestUnreadableDNSPreferenceRequiresManualEnable(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	path := filepath.Join(root, "StatHop", "dns-automatic.txt")
	if err := saveDNSSetting(path, "invalid"); err != nil {
		t.Fatal(err)
	}
	f := OpenWindowsFilter()
	defer f.Close()
	if state := f.State(); state.Automatic || state.Problem == nil {
		t.Fatalf("invalid DNS preference produced state %+v", state)
	}
	if err := f.enable(context.Background(), 0, false); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil || string(contents) != "invalid" {
		t.Fatalf("automatic startup changed the unreadable preference: %q %v", contents, err)
	}
}
