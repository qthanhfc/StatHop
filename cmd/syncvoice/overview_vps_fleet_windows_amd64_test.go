package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"syncvoice/internal/overview"
)

func TestResumeVPSUsesSavedConnectionAndWaitsForFreshData(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	if config, err := os.UserConfigDir(); err != nil || config != dir {
		t.Fatal("test must use isolated VPS settings")
	}
	d := &desktop{}
	d.studio.owner, d.studio.page = d, "sources"
	o := &d.dashboard.overview
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o.ctx = ctx // Saving is tested without contacting a VPS.
	paused := overviewVPSSettings{Label: "Máy đã lưu", Connection: overview.VPSConnection{LocalPort: 19090, Mount: "/data"}}
	id, err := o.vpsFleet.save(overviewVPSFleetPath(), "", &paused)
	if err != nil {
		t.Fatal(err)
	}
	monitor := o.vpsFleet.find(id)
	monitor.data = overview.VPSStats{Updated: time.Now()}
	d.studio.changeVPS(studioAction{
		Action: "vps-on", Value: id, Key: strconv.FormatUint(o.vpsFleet.revision, 10),
		VPS: &studioServerForm{Host: "unsaved", Label: "Unsaved form"},
	})
	want := paused
	want.Enabled = true
	if monitor.settings != want || !monitor.data.Updated.IsZero() || !d.studio.vpsKeepDraft {
		t.Fatalf("resume reused old data or applied the draft: %+v", monitor)
	}
	var reopened overviewVPSFleet
	reopened.load(overviewVPSFleetPath())
	if server := reopened.find(id); server == nil || server.settings != want {
		t.Fatalf("resume did not persist the saved connection: %+v", server)
	}
}

func TestVPSFleetKeepsPrimaryAndExtraSettingsOnRestart(t *testing.T) {
	dir := t.TempDir()
	primaryFile := filepath.Join(dir, "vmass-vps.json")
	fleetFile := filepath.Join(dir, "vps-servers.json")
	primary := overviewVPSSettings{Connection: overview.VPSConnection{SSHHost: "primary-alias"}, Enabled: true}
	if err := writeOverviewVPSSettings(primaryFile, primary); err != nil {
		t.Fatal(err)
	}
	var fleet overviewVPSFleet
	a := overviewVPSSettings{Label: "Máy A", Connection: overview.VPSConnection{SSHHost: "monitor@first", SSHPort: 2222}, Enabled: true}
	b := overviewVPSSettings{Label: "Máy B", Connection: overview.VPSConnection{LocalPort: 19090, Mount: "/data"}, Enabled: true}
	first, err := fleet.save(fleetFile, "", &a)
	if err != nil || first == "" {
		t.Fatalf("first server: %v", err)
	}
	second, err := fleet.save(fleetFile, "", &b)
	if err != nil || first == second || second == "" {
		t.Fatalf("second server: %v", err)
	}
	b.Enabled = false
	if _, err := fleet.save(fleetFile, second, &b); err != nil {
		t.Fatal(err)
	}
	var reopened overviewVPSFleet
	reopened.load(fleetFile)
	if reopened.loadErr != nil || len(reopened.extra) != 2 || reopened.extra[0].id != first ||
		reopened.extra[1].id != second || reopened.extra[0].settings != a || reopened.extra[1].settings != b {
		t.Fatalf("settings changed on restart: %v", reopened.loadErr)
	}
	if _, err := reopened.save(fleetFile, first, nil); err != nil {
		t.Fatal(err)
	}
	var afterRemoval overviewVPSFleet
	afterRemoval.load(fleetFile)
	if afterRemoval.loadErr != nil || len(afterRemoval.extra) != 1 || afterRemoval.extra[0].id != second ||
		afterRemoval.extra[0].settings != b || readOverviewVPSSettings(primaryFile) != primary {
		t.Fatal("removing an extra server changed another server")
	}
}

func TestVPSFleetDoesNotDiscardUnreadableSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "vps-servers.json")
	broken := []byte(`{"incomplete":`)
	if err := os.WriteFile(file, broken, 0600); err != nil {
		t.Fatal(err)
	}
	var fleet overviewVPSFleet
	fleet.load(file)
	settings := overviewVPSSettings{Connection: overview.VPSConnection{SSHHost: "test"}, Enabled: true}
	if _, err := fleet.save(file, "", &settings); err == nil {
		t.Fatal("overwrote unreadable file")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != string(broken) {
		t.Fatal("unreadable file was changed")
	}
}

func TestPhoneVPSFleetPublishesIndependentPublicSamples(t *testing.T) {
	now := time.Now()
	var d desktop
	o := &d.dashboard.overview
	o.vps.settings = overviewVPSSettings{Enabled: true, Label: "Máy chính", Connection: overview.VPSConnection{SSHHost: "private-primary"}}
	o.vps.data = overview.VPSStats{Updated: now, CPUHistory: []float64{13, 14}}
	extra := &additionalVPS{id: "test-extra"}
	extra.settings = overviewVPSSettings{Label: "Máy phụ", Enabled: true, Connection: overview.VPSConnection{SSHHost: "private-extra", SSHPort: 2222}}
	extra.data = overview.VPSStats{Updated: now.Add(-2 * time.Minute), CPUHistory: []float64{47, 49}}
	o.vpsFleet.extra = []*additionalVPS{extra, {id: "paused"}}
	d.publishPhoneDashboard(now, overview.PhoneAI{})
	current := d.phoneDashboard()
	if len(current.VPSList) != 2 || current.VPS.ID != primaryVPSID || current.VPSList[0].CPUHistory[1] != 14 ||
		current.VPSList[1].ID != extra.id || current.VPSList[1].CPUHistory[1] != 49 || !current.VPSList[1].Offline {
		t.Fatalf("mixed or missing samples: %+v", current.VPSList)
	}
	payload, err := json.Marshal(current)
	if err != nil || strings.Contains(string(payload), "private-") || strings.Contains(string(payload), "sshPort") {
		t.Fatal("private configuration leaked into phone data")
	}
	settings := extra.settings
	settings.Connection = overview.VPSConnection{SSHHost: "other-target"}
	extra.apply(settings)
	d.publishPhoneVPS(now)
	next := d.phoneDashboard()
	if !next.VPSList[1].Updated.IsZero() || len(next.VPSList[1].CPUHistory) != 0 ||
		len(current.VPSList[1].CPUHistory) != 2 || len(next.VPSList[0].CPUHistory) != 2 {
		t.Fatal("a connection edit cleared the wrong snapshot or reused old readings")
	}
}
