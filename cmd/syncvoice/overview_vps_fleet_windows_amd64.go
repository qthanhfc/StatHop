package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"syncvoice/internal/overview"
)

const primaryVPSID = "primary"

type overviewVPSMonitor struct {
	settings   overviewVPSSettings
	generation uint64
	cancel     context.CancelFunc
	lastError  error
	checked    time.Time
	finished   time.Time
	data       overview.VPSStats
}

func (v *overviewVPSMonitor) apply(settings overviewVPSSettings) {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	if settings.Connection != v.settings.Connection || settings.Enabled && !v.settings.Enabled {
		v.data = overview.VPSStats{}
	}
	v.settings = settings
	v.generation++
	v.lastError = nil
	v.checked = time.Time{}
	v.finished = time.Time{}
}

func (v *overviewVPSMonitor) snapshot(id string, now time.Time) overview.PhoneVPS {
	return overview.PhoneVPS{
		ID:       id,
		Label:    v.settings.Label,
		VPSStats: v.data,
		Offline:  v.lastError != nil || (!v.data.Updated.IsZero() && now.Sub(v.data.Updated) > 90*time.Second),
	}
}

type additionalVPSSettings struct {
	ID string `json:"id"`
	overviewVPSSettings
}

type additionalVPS struct {
	id string
	overviewVPSMonitor
}

type overviewVPSFleet struct {
	extra    []*additionalVPS
	revision uint64
	loadErr  error
}

func overviewVPSFleetPath() string {
	primary := overviewVPSPath()
	if primary == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(primary), "vps-servers.json")
}

func validVPSLabel(label string) bool {
	return utf8.RuneCountInString(label) <= 64 && strings.IndexFunc(label, unicode.IsControl) == -1
}

func (fleet *overviewVPSFleet) load(file string) {
	if file == "" {
		return
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var records []additionalVPSSettings
	if err == nil {
		err = json.Unmarshal(data, &records)
	}
	if err != nil {
		fleet.loadErr = err
		return
	}
	seen := map[string]bool{primaryVPSID: true}
	var targets []*additionalVPS
	for _, record := range records {
		if record.ID == "" || seen[record.ID] || !validVPSLabel(record.Label) || !record.Connection.Valid() {
			fleet.loadErr = errors.New("invalid VPS configuration")
			return
		}
		seen[record.ID] = true
		targets = append(targets, &additionalVPS{
			id: record.ID, overviewVPSMonitor: overviewVPSMonitor{settings: record.overviewVPSSettings},
		})
	}
	fleet.extra = targets
}

func (fleet *overviewVPSFleet) find(id string) *additionalVPS {
	for _, entry := range fleet.extra {
		if entry.id == id {
			return entry
		}
	}
	return nil
}

// Commit the disk state first. A failed write leaves the running monitors intact.
func (fleet *overviewVPSFleet) save(file, id string, settings *overviewVPSSettings) (string, error) {
	if fleet.loadErr != nil {
		return "", fleet.loadErr
	}
	entry := fleet.find(id)
	if id != "" && entry == nil || settings == nil && entry == nil {
		return "", errors.New("VPS no longer exists")
	}
	if settings != nil && (!settings.Connection.Valid() || !validVPSLabel(settings.Label)) {
		return "", errors.New("invalid VPS settings")
	}
	records := make([]additionalVPSSettings, 0, len(fleet.extra)+1)
	for _, target := range fleet.extra {
		if target == entry {
			if settings != nil {
				records = append(records, additionalVPSSettings{id, *settings})
			}
		} else {
			records = append(records, additionalVPSSettings{target.id, target.settings})
		}
	}
	if entry == nil {
		id = rand.Text()
		records = append(records, additionalVPSSettings{id, *settings})
	}
	if err := writeOverviewJSON(file, records); err != nil {
		return "", err
	}
	switch {
	case entry == nil:
		fleet.extra = append(fleet.extra, &additionalVPS{
			id: id, overviewVPSMonitor: overviewVPSMonitor{settings: *settings},
		})
	case settings == nil:
		entry.apply(overviewVPSSettings{})
		fleet.extra = slices.DeleteFunc(fleet.extra, func(other *additionalVPS) bool { return other == entry })
	default:
		entry.apply(*settings)
	}
	fleet.revision++
	return id, nil
}

// replace swaps in a checked list. Servers with unchanged settings keep running.
func (fleet *overviewVPSFleet) replace(file string, records []additionalVPSSettings) error {
	if records == nil {
		records = []additionalVPSSettings{}
	}
	if err := writeOverviewJSON(file, records); err != nil {
		return err
	}
	var next []*additionalVPS
	for _, record := range records {
		entry := fleet.find(record.ID)
		if entry == nil {
			entry = &additionalVPS{id: record.ID}
		}
		if entry.settings != record.overviewVPSSettings {
			entry.apply(record.overviewVPSSettings)
		}
		next = append(next, entry)
	}
	for _, entry := range fleet.extra {
		if !slices.Contains(next, entry) {
			entry.apply(overviewVPSSettings{})
		}
	}
	fleet.extra, fleet.loadErr = next, nil
	fleet.revision++
	return nil
}

func (o *desktopOverview) phoneVPSSnapshots(now time.Time) []overview.PhoneVPS {
	var result []overview.PhoneVPS
	if o.vps.settings.Enabled {
		result = append(result, o.vps.snapshot(primaryVPSID, now))
	}
	for _, entry := range o.vpsFleet.extra {
		if entry.settings.Enabled {
			result = append(result, entry.snapshot(entry.id, now))
		}
	}
	return result
}

func (o *desktopOverview) vpsMonitors() []*overviewVPSMonitor {
	monitors := make([]*overviewVPSMonitor, 0, 1+len(o.vpsFleet.extra))
	monitors = append(monitors, &o.vps.overviewVPSMonitor)
	for _, target := range o.vpsFleet.extra {
		monitors = append(monitors, &target.overviewVPSMonitor)
	}
	return monitors
}

func (d *desktop) refreshOverviewVPS() { d.refreshVPSMonitors(false) }

func (d *desktop) refreshVPSForAlerts() { d.refreshVPSMonitors(true) }

func (d *desktop) refreshVPSMonitors(alertsOnly bool) {
	o := &d.dashboard.overview
	if o.ctx == nil || o.ctx.Err() != nil {
		return
	}
	now := time.Now()
	monitors := o.vpsMonitors()
	// Bound simultaneous reads. The server whose last check is oldest goes first.
	slots := 4
	for _, v := range monitors {
		if v.cancel != nil {
			slots--
		}
	}
	slices.SortStableFunc(monitors, func(a, b *overviewVPSMonitor) int { return a.checked.Compare(b.checked) })
	for _, v := range monitors {
		if slots <= 0 {
			break
		}
		if !v.settings.Enabled || v.cancel != nil || now.Sub(v.checked) < time.Minute || alertsOnly && !d.alertWatchesVPS(v) {
			continue
		}
		slots--
		d.checkOverviewVPS(o.ctx, v, now)
	}
}

func (d *desktop) checkOverviewVPS(parent context.Context, v *overviewVPSMonitor, now time.Time) {
	ctx, cancel := context.WithCancel(parent)
	v.cancel = cancel
	v.checked = now
	connection, generation := v.settings.Connection, v.generation
	go func() {
		defer cancel()
		data, err := overview.ReadVPS(ctx, connection)
		d.onUI(func() {
			if v.generation != generation {
				return
			}
			v.cancel = nil
			v.lastError = err
			if err == nil {
				v.data = data
			}
			now := time.Now()
			v.finished = now
			d.finishVPSSourceCheck(v, err, now)
			d.publishPhoneVPS(now)
			d.renderOverviewVPS(now)
			d.studio.refresh()
		})
	}()
}
