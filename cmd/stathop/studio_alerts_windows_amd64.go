package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/windows"
	"stathop/internal/overview"
	"stathop/internal/userdata"
)

const alertMaxRules, alertMaxHistory = 32, 100

type alertEntry struct {
	ID, Name, Kind, Detail string
	At                     time.Time
	Value                  *float64
	Quiet, Test            bool
}
type alertFile struct {
	Rules      []overview.AlertRule
	Quiet      bool
	Start, End int
	History    []alertEntry
	Active     map[string]bool
}
type alertStudio struct {
	alertFile
	Targets      []studioOption
	Problem      string
	EditedID     string
	EditRevision uint64
	Available    map[string]bool
}
type desktopAlerts struct {
	file         alertFile
	path         string
	problem      bool
	editedID     string
	editRevision uint64
	progress     map[string]overview.AlertProgress
	resets       map[string]overview.AlertResetProgress
	claudeQuota  overview.PhoneUsage
	claudeCheck  localAIRead
}

func defaultAlerts() alertFile {
	return alertFile{Start: 1380, End: 420, Active: map[string]bool{}, Rules: []overview.AlertRule{
		{ID: "disk-c", Kind: overview.AlertDisk, Target: "C:", Threshold: 90},
		{ID: "vps-cpu", Kind: overview.AlertVPSCPU, Target: primaryVPSID, Threshold: 90, HoldSeconds: 300},
	}}
}

func (a *desktopAlerts) load() {
	dir, err := userdata.Settings()
	if err != nil {
		a.file = defaultAlerts()
		a.problem = true
		return
	}
	*a = loadDesktopAlerts(filepath.Join(dir, "alerts.json"))
}

func loadDesktopAlerts(path string) desktopAlerts {
	a := desktopAlerts{path: path, file: defaultAlerts(), progress: map[string]overview.AlertProgress{}}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return a
	}
	if err != nil {
		a.problem = true
		return a
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 128*1024+1))
	var cfg alertFile
	if err != nil || len(data) > 128*1024 || json.Unmarshal(data, &cfg) != nil || !validAlertFile(cfg) {
		a.problem = true
		return a
	}
	a.file = cfg
	if a.file.Active == nil {
		a.file.Active = map[string]bool{}
	}
	return a
}

func validAlertFile(f alertFile) bool {
	if f.Rules == nil || len(f.Rules) > alertMaxRules || len(f.History) > alertMaxHistory ||
		f.Start < 0 || f.Start >= 1440 || f.End < 0 || f.End >= 1440 || f.Quiet && f.Start == f.End {
		return false
	}
	ids := map[string]bool{}
	for _, r := range f.Rules {
		if !r.Valid() || r.ID == "" || len(r.ID) > 64 || ids[r.ID] || len(r.Name) > 240 || strings.ContainsFunc(r.Name, unicode.IsControl) {
			return false
		}
		ids[r.ID] = true
	}
	for id := range f.Active {
		if !ids[id] {
			return false
		}
	}
	return true
}

func writeAlertFile(path string, f alertFile) error {
	if path == "" || !validAlertFile(f) {
		return errors.New("invalid alert configuration")
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "alerts-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, bytes.NewReader(data))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return windows.MoveFileEx(windows.StringToUTF16Ptr(tmp.Name()), windows.StringToUTF16Ptr(path), windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func (a *desktopAlerts) needs(kind string) bool {
	for _, r := range a.file.Rules {
		if r.Enabled && r.Kind == kind {
			return true
		}
	}
	return false
}

func (d *desktop) alertTargets() []studioOption {
	out := []studioOption{}
	o := &d.dashboard.overview
	if o.vps.settings.Enabled || o.vps.settings.Connection != (overview.VPSConnection{}) {
		label := o.vps.settings.Label
		if label == "" {
			label = d.text("VPS chính", "Primary VPS")
		}
		out = append(out, studioOption{Code: primaryVPSID, Label: label, Disabled: !o.vps.settings.Enabled})
	}
	for _, v := range o.vpsFleet.extra {
		label := v.settings.Label
		if label == "" {
			label = "VPS"
		}
		out = append(out, studioOption{Code: v.id, Label: label, Disabled: !v.settings.Enabled})
	}
	return out
}

func (d *desktop) alertSample(now time.Time, r overview.AlertRule) (overview.AlertSample, time.Duration) {
	o := &d.dashboard.overview
	if r.Kind == overview.AlertDisk {
		for _, disk := range o.host.current.Storage {
			if disk.Name == r.Target && disk.Total > 0 && disk.Available <= disk.Total {
				return overview.AlertSample{At: o.host.current.At, Value: 100 * float64(disk.Total-disk.Available) / float64(disk.Total)}, 15 * time.Second
			}
		}
		return overview.AlertSample{}, 15 * time.Second
	}
	if r.Kind != overview.AlertVPSCPU {
		return d.extraAlertSample(now, r)
	}
	v := d.alertVPS(r.Target)
	if v != nil && v.settings.Enabled && v.lastError == nil && v.data.CPU != nil {
		return overview.AlertSample{At: v.data.CPUSampleAt, Value: *v.data.CPU, Sequence: v.data.CPUSampleID}, 90 * time.Second
	}
	return overview.AlertSample{}, 90 * time.Second
}

func (d *desktop) alertTitle(r overview.AlertRule) string {
	if r.Name != "" {
		return r.Name
	}
	switch r.Kind {
	case overview.AlertDisk:
		return d.text("Ổ C sắp đầy", "C: drive nearly full")
	case overview.AlertTemperature:
		return d.text("Nhiệt độ CPU cao", "High CPU temperature")
	case overview.AlertAIQuota:
		return d.text("Sắp hết hạn mức AI", "AI quota running low")
	case overview.AlertAIReset:
		return d.text("Hạn mức AI đã reset", "AI quota reset")
	case overview.AlertVPSService:
		return d.text("Dịch vụ VPS báo dừng", "VPS service reported stopped")
	case overview.AlertVPSUnavailable:
		return d.text("Không đọc được dữ liệu VPS", "Could not read VPS data")
	default:
		return d.text("CPU VPS vượt ngưỡng", "VPS CPU above threshold")
	}
}

func (a *desktopAlerts) append(e alertEntry) {
	a.file.History = append(a.file.History, e)
	if len(a.file.History) > alertMaxHistory {
		a.file.History = slices.Clone(a.file.History[len(a.file.History)-alertMaxHistory:])
	}
}

func (d *desktop) alertNotice(e alertEntry) {
	if e.Quiet || d.tray == nil {
		return
	}
	body := e.Detail
	if e.Test {
		body = d.text("Thông báo thử, không phải sự cố thật.", "Test notification, not a real incident.")
	} else if e.Value != nil {
		if body != "" {
			body += " · "
		}
		unit, value := "%", *e.Value
		if e.Kind == overview.AlertTemperature {
			unit = "°C"
			if d.options.Fahrenheit {
				unit, value = "°F", value*9/5+32
			}
		}
		body += fmt.Sprintf(d.text("Chỉ số đo được: %.1f%s", "Measured value: %.1f%s"), value, unit)
	}
	_ = d.tray.ShowInfo(e.Name, body)
}

func (d *desktop) tickAlerts(now time.Time) {
	a := &d.studio.alerts
	if a.progress == nil || a.path == "" {
		return
	}
	if a.resets == nil {
		a.resets = map[string]overview.AlertResetProgress{}
	}
	changed := false
	for _, r := range a.file.Rules {
		if !r.Enabled {
			continue
		}
		var value *float64
		if r.Kind == overview.AlertAIReset {
			u, limit, _ := d.alertLimit(now, r)
			state := a.resets[r.ID]
			fire := state.Observe(now, u.Updated, limit, u.Plan+"|"+u.QuotaGroup)
			a.resets[r.ID] = state
			if !fire {
				continue
			}
			value = limit.Used
		} else {
			p, ok := a.progress[r.ID]
			if !ok {
				p.Active = a.file.Active[r.ID]
			}
			sample, gap := d.alertSample(now, r)
			fire, recover := p.Observe(r, now, sample, gap)
			a.progress[r.ID] = p
			if recover {
				delete(a.file.Active, r.ID)
				changed = true
			}
			if !fire {
				continue
			}
			a.file.Active[r.ID] = true
			if r.Kind != overview.AlertVPSService && r.Kind != overview.AlertVPSUnavailable {
				value = &sample.Value
			}
		}
		e := alertEntry{ID: r.ID, Name: d.alertTitle(r), Kind: r.Kind, Detail: d.alertDetail(r), At: now, Value: value,
			Quiet: overview.AlertQuiet(now, a.file.Quiet, a.file.Start, a.file.End)}
		a.append(e)
		d.alertNotice(e)
		changed = true
	}
	if changed {
		a.problem = writeAlertFile(a.path, a.file) != nil
	}
}

type alertEdit struct {
	Rule       overview.AlertRule
	Quiet      bool
	Start, End int
}

func (s *studioView) editAlert(r studioAction) {
	d, a := s.owner, &s.alerts
	f := a.file
	f.Rules = slices.Clone(f.Rules)
	f.History = slices.Clone(f.History)
	f.Active = map[string]bool{}
	for k, v := range a.file.Active {
		f.Active[k] = v
	}
	i := slices.IndexFunc(f.Rules, func(rule overview.AlertRule) bool { return rule.ID == r.Key })
	reset := ""
	switch r.Action {
	case "alert-save":
		if r.Alert == nil {
			return
		}
		q := r.Alert.Rule
		q.Name = strings.TrimSpace(q.Name)
		q.ID = r.Key
		if r.Key == "" {
			var raw [12]byte
			if _, err := rand.Read(raw[:]); err != nil {
				return
			}
			q.ID = hex.EncodeToString(raw[:])
		} else if i < 0 {
			return
		}
		if alertVPSKind(q.Kind) && !slices.ContainsFunc(d.alertTargets(), func(t studioOption) bool { return t.Code == q.Target && (!q.Enabled || !t.Disabled) }) {
			s.feedback = d.text("Chọn một VPS đã thêm trong Nguồn dữ liệu.", "Choose a VPS already added in Data sources.")
			return
		}
		if i < 0 {
			f.Rules = append(f.Rules, q)
		} else {
			old := f.Rules[i]
			if old.Kind != q.Kind || old.Target != q.Target || old.Metric != q.Metric || old.Threshold != q.Threshold || old.HoldSeconds != q.HoldSeconds || old.Enabled != q.Enabled {
				reset = q.ID
			}
			f.Rules[i] = q
		}
	case "alert-toggle":
		if i < 0 {
			return
		}
		q := &f.Rules[i]
		if !q.Enabled && alertVPSKind(q.Kind) && !slices.ContainsFunc(d.alertTargets(), func(t studioOption) bool { return t.Code == q.Target && !t.Disabled }) {
			return
		}
		q.Enabled = !q.Enabled
		reset = r.Key
	case "alert-delete":
		if i < 0 {
			return
		}
		f.Rules = slices.Delete(f.Rules, i, i+1)
		reset = r.Key
	case "alert-quiet":
		if r.Alert == nil {
			return
		}
		f.Quiet, f.Start, f.End = r.Alert.Quiet, r.Alert.Start, r.Alert.End
	case "alert-test":
		if i < 0 {
			return
		}
		now := time.Now()
		q := f.Rules[i]
		e := alertEntry{ID: q.ID, Name: d.alertTitle(q), Kind: q.Kind, Detail: d.alertDetail(q), At: now, Test: true,
			Quiet: overview.AlertQuiet(now, f.Quiet, f.Start, f.End)}
		tmp := desktopAlerts{file: f}
		tmp.append(e)
		f = tmp.file
		if err := writeAlertFile(a.path, f); err != nil {
			s.feedback = d.text("Không lưu được thông báo thử.", "Could not save the test notification.")
			return
		}
		a.file = f
		a.problem = false
		d.alertNotice(e)
		s.feedback = d.text("Đã ghi thông báo thử vào lịch sử.", "Test notification was recorded.")
		return
	default:
		return
	}
	if reset != "" {
		delete(f.Active, reset)
	}
	if err := writeAlertFile(a.path, f); err != nil {
		s.feedback = d.text("Không lưu được. Kiểm tra ngưỡng, thời lượng, trùng giờ hoặc quyền ghi.", "Could not save. Check threshold, duration, quiet hours, or write permissions.")
		return
	}
	delete(a.progress, reset)
	delete(a.resets, reset)
	if r.Action == "alert-save" {
		a.editedID = ""
		a.editRevision++
	}
	a.file = f
	a.problem = false
	s.feedback = d.text("Đã lưu cảnh báo.", "Alert settings saved.")
}
func (d *desktop) alertWatchesVPS(v *overviewVPSMonitor) bool {
	o := &d.dashboard.overview
	id := primaryVPSID
	if v != &o.vps.overviewVPSMonitor {
		id = ""
		for _, node := range o.vpsFleet.extra {
			if v == &node.overviewVPSMonitor {
				id = node.id
				break
			}
		}
	}
	for _, r := range d.studio.alerts.file.Rules {
		if r.Enabled && alertVPSKind(r.Kind) && r.Target == id {
			return true
		}
	}
	return false
}
