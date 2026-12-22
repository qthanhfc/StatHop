package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"syncvoice/internal/overview"
)

func TestAlertStudioStorageAndDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alerts.json")
	d := &desktop{}
	s := &d.studio
	s.owner = d
	s.alerts = loadDesktopAlerts(path)
	a := &s.alerts
	now := time.Date(2026, 12, 21, 23, 30, 0, 0, time.Local)
	s.editAlert(studioAction{Action: "alert-quiet", Alert: &alertEdit{Quiet: true, Start: 1380, End: 420}})
	s.editAlert(studioAction{Action: "alert-toggle", Key: "disk-c"})
	sample := func(at time.Time, available uint64) {
		d.dashboard.overview.host.current = overview.HostSnapshot{At: at, Storage: []overview.HostDisk{
			{Name: "D:", Total: 100, Available: 0}, {Name: "C:", Total: 100, Available: available},
		}}
		d.tickAlerts(at)
	}
	sample(now, 25)
	if len(a.file.History) != 0 {
		t.Fatal("used wrong drive")
	}
	sample(now.Add(time.Second), 5)
	if len(a.file.History) != 1 || !a.file.History[0].Quiet || !a.file.Active["disk-c"] {
		t.Fatal("missing quiet alert")
	}
	s.alerts = loadDesktopAlerts(path)
	if !s.alerts.file.Quiet || !s.alerts.file.Rules[0].Enabled || !s.alerts.file.Active["disk-c"] {
		t.Fatal("state not persisted")
	}
	sample(now.Add(2*time.Second), 4)
	if len(a.file.History) != 1 {
		t.Fatal("repeat after restarting")
	}
	old := a.file.Rules[0]
	old.Name = "Renamed"
	s.editAlert(studioAction{Action: "alert-save", Key: old.ID, Alert: &alertEdit{Rule: old}})
	sample(now.Add(3*time.Second), 3)
	if len(a.file.History) != 1 {
		t.Fatal("rename rearmed")
	}
	sample(now.Add(4*time.Second), 11)
	sample(now.Add(5*time.Second), 5)
	if len(a.file.History) != 2 {
		t.Fatal("failed to rearm")
	}
	s.editAlert(studioAction{Action: "alert-test", Key: "disk-c"})
	if len(a.file.History) != 3 || !a.file.History[2].Test {
		t.Fatal("test not marked")
	}
	s.editAlert(studioAction{Action: "alert-delete", Key: "disk-c"})
	reload := loadDesktopAlerts(path)
	if len(reload.file.History) != 3 || len(reload.file.Rules) != 1 {
		t.Fatal("deleting rule removed history or was not saved")
	}
}

func TestAlertSaveResetsEditorOnlyAfterSuccessfulWrite(t *testing.T) {
	d := &desktop{}
	s := &d.studio
	s.owner = d
	s.alerts = loadDesktopAlerts(filepath.Join(t.TempDir(), "alerts.json"))
	rule := s.alerts.file.Rules[0]
	rule.Name = "Updated"
	s.editAlert(studioAction{Action: "alert-save", Key: rule.ID, Alert: &alertEdit{Rule: rule}})
	if s.alerts.editRevision != 1 || s.alerts.editedID != "" || s.alerts.file.Rules[0].Name != "Updated" {
		t.Fatal("a successful edit should persist the rule and request a new form")
	}
	s.alerts.path = ""
	rule.Name = "Unsaved"
	s.editAlert(studioAction{Action: "alert-save", Key: rule.ID, Alert: &alertEdit{Rule: rule}})
	if s.alerts.editRevision != 1 || s.alerts.file.Rules[0].Name != "Updated" {
		t.Fatal("a failed save must preserve the editor and the stored rule")
	}
}

func TestAlertPhaseTwoIsolatesHealthAndQuota(t *testing.T) {
	now := time.Now()
	d := &desktop{}
	o := &d.dashboard.overview
	o.vps.settings.Enabled = true
	o.vps.finished = now
	o.vps.data.Services = &overview.VPSServices{SampleAt: now, SampleID: 43}
	service := overview.AlertRule{Kind: overview.AlertVPSService, Target: primaryVPSID, Metric: "postgres", HoldSeconds: 120}
	lost := overview.AlertRule{Kind: overview.AlertVPSUnavailable, Target: primaryVPSID, HoldSeconds: 120}
	if s, _ := d.alertSample(now, service); !s.At.IsZero() {
		t.Fatal("unknown status became stopped")
	}
	up := 0.0
	o.vps.data.Services.Postgres = &up
	if s, _ := d.alertSample(now, service); s.Value != 1 || s.Sequence != 43 {
		t.Fatal("confirmed stop missed")
	}
	o.vps.lastError = errors.New("test transport failure")
	if s, _ := d.alertSample(now, service); !s.At.IsZero() {
		t.Fatal("connection error became stopped")
	}
	if s, _ := d.alertSample(now, lost); s.Value != 1 {
		t.Fatal("missing source failure")
	}
	o.vps.settings.Enabled = false
	if s, _ := d.alertSample(now, lost); !s.At.IsZero() {
		t.Fatal("paused source became down")
	}
	hot := 103.0
	o.sensors = overview.PhoneSensors{Temperature: &hot, TemperatureAt: now, TemperatureReader: "file", TemperatureSource: "gpu"}
	temp := overview.AlertRule{Kind: overview.AlertTemperature, Target: "cpu", Threshold: 85}
	if s, _ := d.alertSample(now, temp); !s.At.IsZero() {
		t.Fatal("GPU data counted as CPU temperature")
	}
	o.sensors.TemperatureSource = "cpu"
	if s, gap := d.alertSample(now, temp); s.At.IsZero() || s.Value != 103 {
		t.Fatal("fresh CPU sensor missing")
	} else {
		p := overview.AlertProgress{}
		if raised, _ := p.Observe(temp, now, s, gap); !raised {
			t.Fatal("temperature above 100 not supported")
		}
	}
	o.localAI.Antigravity = overview.PhoneUsage{Updated: now, FiveHours: &overview.PhoneLimit{Used: &up}}
	q := overview.AlertRule{Kind: overview.AlertAIQuota, Target: "antigravity", Metric: "week", Threshold: 90}
	if s, _ := d.alertSample(now, q); !s.At.IsZero() {
		t.Fatal("missing weekly bucket became zero")
	}
	q.Metric = "5h"
	if s, _ := d.alertSample(now, q); s.At.IsZero() || s.Value != 0 {
		t.Fatal("reported zero was discarded")
	}
	if s, _ := d.alertSample(now.Add(4*time.Minute), q); !s.At.IsZero() {
		t.Fatal("stale quota used")
	}
}
