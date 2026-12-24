package main

import (
	"slices"
	"time"

	"syncvoice/internal/overview"
)

type sourceRead struct {
	OK bool
	At time.Time
}

type studioSourceEntry struct {
	Key, Name, Status, Detail string
	CheckedAt                 int64 `json:",omitempty"`
}

type studioSourceCheck struct {
	Scope   string
	Started time.Time
	Results []studioSourceEntry
}

func (check studioSourceCheck) pending(key string) bool {
	return slices.ContainsFunc(check.Results, func(result studioSourceEntry) bool {
		return result.Status == "checking" && (key == "" || result.Key == key)
	})
}

func (check *studioSourceCheck) finish(key, status, detail string, now time.Time) {
	for i := range check.Results {
		result := &check.Results[i]
		if result.Key == key && result.Status == "checking" {
			result.Status, result.Detail, result.CheckedAt = status, detail, now.UnixMilli()
			return
		}
	}
}

func (check *studioSourceCheck) begin(scope string, health []studioSourceEntry, now time.Time) bool {
	if check.Scope == "all" && check.pending("") || scope != "all" && check.pending(scope) {
		return false
	}
	if scope == "all" || !check.pending("") {
		*check = studioSourceCheck{Started: now}
	}
	check.Scope = scope
	for _, source := range health {
		if scope != "all" && source.Key != scope {
			continue
		}
		if source.Status != "paused" && source.Key != "vps-config" {
			source.Status, source.Detail = "checking", ""
		}
		index := slices.IndexFunc(check.Results, func(result studioSourceEntry) bool { return result.Key == source.Key })
		if index < 0 {
			check.Results = append(check.Results, source)
		} else {
			check.Results[index] = source
		}
	}
	return true
}

func sourceFresh(updated, now time.Time, age time.Duration) bool {
	elapsed := now.Sub(updated)
	return !updated.IsZero() && elapsed >= -time.Minute && elapsed < age
}

func sourceStatus(hasData bool, updated, now time.Time, age time.Duration, read sourceRead, attempted bool) string {
	if hasData {
		if attempted && !read.OK && !updated.After(read.At) || !sourceFresh(updated, now, age) {
			return "stale"
		}
		return "ok"
	}
	if attempted {
		return "failed"
	}
	return "waiting"
}

func (o *desktopOverview) visitVPS(visit func(string, *overviewVPSMonitor)) {
	if o.vps.settings.Connection.Valid() {
		visit(primaryVPSID, &o.vps.overviewVPSMonitor)
	}
	for _, item := range o.vpsFleet.extra {
		visit(item.id, &item.overviewVPSMonitor)
	}
}

func (d *desktop) vpsSourceName(id string, monitor *overviewVPSMonitor) string {
	if label := monitor.settings.Label; label != "" {
		return label
	}
	if name := monitor.data.Name; name != "" {
		return name
	}
	if host := monitor.settings.Connection.SSHHost; host != "" {
		return host
	}
	if id == primaryVPSID {
		return d.text("VPS chính", "Primary VPS")
	}
	return d.text("VPS qua cổng PC", "VPS through a local port")
}

func (d *desktop) sourceHealth(now time.Time) []studioSourceEntry {
	o := &d.dashboard.overview
	snapshot := o.phoneSnapshot.Load()
	if snapshot == nil {
		snapshot = &overview.PhoneDashboard{}
	}
	sources := make([]studioSourceEntry, 0, 5+len(o.vpsFleet.extra)+1)
	add := func(key, name string, hasData bool, updated time.Time, age time.Duration) {
		read, attempted := o.sourceReads[key]
		sources = append(sources, studioSourceEntry{
			Key: key, Name: name, Status: sourceStatus(hasData, updated, now, age, read, attempted),
		})
	}
	add("claude", "Claude", snapshot.AI.Claude.HasMetrics(), snapshot.AI.Claude.Updated, 15*time.Minute)
	add("codex", "Codex", snapshot.AI.Codex.HasMetrics(), snapshot.AI.Codex.Updated, 15*time.Minute)
	add("antigravity", "Antigravity", snapshot.AI.Antigravity.HasMetrics(), snapshot.AI.Antigravity.Updated, 15*time.Minute)
	for _, monitor := range o.additionalAI {
		sources = append(sources, studioSourceEntry{Key: additionalAIKey(monitor.config.ID), Name: monitor.config.Name,
			Status: monitor.read.status(now), Detail: utilityProblem(d, monitor.read.err)})
	}
	add("computer", d.text("Máy tính", "Computer"), sourceHostData(snapshot.Host), snapshot.Host.Updated, 15*time.Second)
	var weatherUpdated time.Time
	if o.weather != nil {
		weatherUpdated = o.weather.Updated
	}
	add("weather", d.text("Thời tiết", "Weather")+" · "+o.weatherPlace.Name, o.weather != nil, weatherUpdated, 90*time.Minute)
	u := &o.utilities
	if u.calendarKind() != "" {
		sources = append(sources, studioSourceEntry{Key: "calendar", Name: d.text("Lịch", "Calendar"),
			Status: u.calendar.status(now), Detail: utilityProblem(d, u.calendar.err)})
	}
	if u.settings.Repo != "" {
		sources = append(sources, studioSourceEntry{Key: "github-ci", Name: "GitHub CI",
			Status: u.github.status(now), Detail: utilityProblem(d, u.github.err)})
	}
	o.visitVPS(func(id string, monitor *overviewVPSMonitor) {
		source := studioSourceEntry{Key: "vps:" + id, Name: d.vpsSourceName(id, monitor), Status: "waiting"}
		switch {
		case !monitor.settings.Enabled:
			source.Status = "paused"
		case monitor.lastError != nil:
			source.Status = "failed"
			source.Detail = d.overviewVPSConnectionError(monitor.settings.Connection, monitor.lastError)
		case sourceFresh(monitor.data.Updated, now, 90*time.Second):
			source.Status = "ok"
		case !monitor.data.Updated.IsZero():
			source.Status = "stale"
		}
		sources = append(sources, source)
	})
	if o.vpsFleet.loadErr != nil {
		sources = append(sources, studioSourceEntry{
			Key: "vps-config", Name: d.text("Cấu hình VPS", "VPS configuration"), Status: "failed",
			Detail: d.text("Không đọc được danh sách VPS đã lưu trên PC.", "The saved VPS list on this computer could not be read."),
		})
	}
	return sources
}

func sourceHostData(host overview.PhoneHost) bool {
	return host.CPU != nil || host.Memory != nil || host.Disk != nil || host.Down != nil || host.Up != nil
}

func (d *desktop) recordSourceRead(key string, ok bool, now time.Time) {
	o := &d.dashboard.overview
	if o.sourceReads == nil {
		o.sourceReads = make(map[string]sourceRead)
	}
	o.sourceReads[key] = sourceRead{OK: ok, At: now}
	d.logSource(key, ok, nil)
	status, detail := "ok", ""
	if !ok {
		status = "failed"
		detail = d.text("Lần kiểm tra này chưa đọc được số liệu.", "This check did not return data.")
	}
	d.studio.sourceCheck.finish(key, status, detail, now)
}

func (d *desktop) finishComputerCheck(now time.Time) {
	check := &d.studio.sourceCheck
	o := &d.dashboard.overview
	if !check.pending("computer") || o.sensorsBusy || o.host.current.At.Before(check.Started) {
		return
	}
	host := d.currentPhoneHost()
	d.recordSourceRead("computer", sourceHostData(host), now)
}

func (s *studioView) startSourceCheck(scope string) {
	d := s.owner
	o := &d.dashboard.overview
	if o.ctx == nil || o.ctx.Err() != nil {
		return
	}
	switch scope {
	case "all", "claude", "codex", "antigravity", "calendar", "github-ci", "weather":
	default:
		if !slices.ContainsFunc(o.additionalAI, func(m *additionalAIMonitor) bool { return additionalAIKey(m.config.ID) == scope }) {
			return
		}
	}
	now := time.Now()
	if !s.sourceCheck.begin(scope, d.sourceHealth(now), now) {
		return
	}
	d.refreshAdditionalAI(scope, now, true)
	if scope == "all" || scope == "calendar" || scope == "github-ci" {
		d.refreshUtilitySources(scope, now, true)
	}
	if scope == "all" || scope == "codex" {
		d.refreshOverviewCodex()
	}
	if scope == "all" || scope == "claude" {
		d.refreshClaudePhoneAI(now, true)
		d.refreshTokenLogs(now, true)
	}
	if scope == "all" || scope == "antigravity" {
		d.refreshAntigravityPhoneAI(now, true)
	}
	if scope == "all" || scope == "weather" {
		d.refreshWeather(now, true)
	}
	if scope == "all" {
		o.host.sampleRequested.Store(true)
		if !o.sensorsBusy {
			o.sensorsRead = time.Time{}
		}
		d.refreshPhoneDashboard()
		o.visitVPS(func(_ string, monitor *overviewVPSMonitor) {
			if monitor.settings.Enabled && monitor.cancel == nil {
				monitor.checked = time.Time{}
			}
		})
		d.refreshOverviewVPS()
	}
}

func (d *desktop) finishVPSSourceCheck(monitor *overviewVPSMonitor, err error, now time.Time) {
	d.dashboard.overview.visitVPS(func(id string, candidate *overviewVPSMonitor) {
		if monitor != candidate {
			return
		}
		status, detail := "ok", ""
		if err != nil {
			status, detail = "failed", d.overviewVPSConnectionError(monitor.settings.Connection, err)
		}
		d.studio.sourceCheck.finish("vps:"+id, status, detail, now)
	})
}
