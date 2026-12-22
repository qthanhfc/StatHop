package main

import (
	"fmt"
	"time"

	"syncvoice/internal/overview"
)

func alertVPSKind(kind string) bool {
	return kind == overview.AlertVPSCPU || kind == overview.AlertVPSUnavailable || kind == overview.AlertVPSService
}

func (a *desktopAlerts) watchesAI(provider string) bool {
	for _, r := range a.file.Rules {
		if r.Enabled && r.Target == provider && (r.Kind == overview.AlertAIQuota || r.Kind == overview.AlertAIReset) {
			return true
		}
	}
	return false
}

func (d *desktop) refreshAlertSources(now time.Time, phoneActive bool) {
	o, a := &d.dashboard.overview, &d.studio.alerts
	if o.ctx == nil || o.ctx.Err() != nil {
		return
	}
	if !phoneActive {
		if a.needs(overview.AlertTemperature) {
			d.refreshPhoneSensors(now)
		}
		if a.watchesAI("codex") && now.Sub(o.codexChecked) >= time.Minute {
			d.refreshOverviewCodex()
		}
		if a.watchesAI("antigravity") {
			d.refreshAntigravityPhoneAI(now, false)
		}
	}
	if a.watchesAI("claude") && a.claudeCheck.start(o.ctx, now, false) {
		go func() {
			quota := overview.ReadDesktopClaudeAlertQuota(time.Now())
			d.onUI(func() { a.claudeQuota = quota; a.claudeCheck.busy = false })
		}()
	}
}

func (d *desktop) alertLimit(now time.Time, r overview.AlertRule) (overview.PhoneUsage, *overview.PhoneLimit, time.Duration) {
	o := &d.dashboard.overview
	u := overview.PhoneUsage{}
	maxAge := 3 * time.Minute
	switch r.Target {
	case "codex":
		u = (overview.PhoneAI{}).WithCollectors(o.codexData, nil, now).Codex
	case "antigravity":
		u = o.localAI.Antigravity
	case "claude":
		u = d.studio.alerts.claudeQuota
		maxAge = 5 * time.Minute
	}
	if result, ok := o.sourceReads[r.Target]; r.Target != "claude" && ok && !result.OK && !u.Updated.After(result.At) {
		return overview.PhoneUsage{}, nil, maxAge
	}
	if u.Updated.IsZero() || u.Updated.After(now) || now.Sub(u.Updated) > maxAge {
		return overview.PhoneUsage{}, nil, maxAge
	}
	limit := u.FiveHours
	if r.Metric == "week" {
		limit = u.Week
	}
	if limit == nil || limit.Used == nil {
		return u, nil, maxAge
	}
	// Do not turn the previous cycle's quota into a crossing after its end.
	if limit.Reset > 0 && (r.Kind == overview.AlertAIQuota && now.Unix() >= limit.Reset || u.Updated.Unix() >= limit.Reset) {
		return u, nil, maxAge
	}
	return u, limit, maxAge
}

func (d *desktop) extraAlertSample(now time.Time, r overview.AlertRule) (overview.AlertSample, time.Duration) {
	o := &d.dashboard.overview
	if r.Kind == overview.AlertTemperature {
		s := o.sensors
		if s.Temperature != nil && s.TemperatureSource == "cpu" && s.TemperatureReader != "" {
			return overview.AlertSample{At: s.TemperatureAt, Value: *s.Temperature}, 30 * time.Second
		}
		return overview.AlertSample{}, 30 * time.Second
	}
	if r.Kind == overview.AlertAIQuota {
		u, limit, age := d.alertLimit(now, r)
		if limit != nil {
			return overview.AlertSample{At: u.Updated, Value: *limit.Used}, age
		}
		return overview.AlertSample{}, age
	}
	v := d.alertVPS(r.Target)
	if v == nil || !v.settings.Enabled {
		return overview.AlertSample{}, 95 * time.Second
	}
	if r.Kind == overview.AlertVPSUnavailable {
		var failed float64
		if v.lastError != nil {
			failed = 1
		}
		return overview.AlertSample{At: v.finished, Value: failed}, 95 * time.Second
	}
	if r.Kind == overview.AlertVPSService && v.lastError == nil && v.data.Services != nil {
		p := v.data.Services
		var up *float64
		switch r.Metric {
		case "nginx":
			up = p.Nginx
		case "docker":
			up = p.Docker
		case "postgres":
			up = p.Postgres
		case "redis":
			up = p.Redis
		}
		if up != nil && (*up == 0 || *up == 1) {
			return overview.AlertSample{At: p.SampleAt, Sequence: p.SampleID, Value: 1 - *up}, 95 * time.Second
		}
	}
	return overview.AlertSample{}, 95 * time.Second
}

func (d *desktop) alertVPS(id string) *overviewVPSMonitor {
	o := &d.dashboard.overview
	if id == primaryVPSID {
		return &o.vps.overviewVPSMonitor
	}
	for _, v := range o.vpsFleet.extra {
		if v.id == id {
			return &v.overviewVPSMonitor
		}
	}
	return nil
}

func (d *desktop) alertDetail(r overview.AlertRule) string {
	if alertVPSKind(r.Kind) {
		label := ""
		for _, t := range d.alertTargets() {
			if t.Code == r.Target {
				label = t.Label
				break
			}
		}
		if r.Kind == overview.AlertVPSService {
			return label + " · " + r.Metric
		}
		return label
	}
	if r.Kind == overview.AlertAIQuota || r.Kind == overview.AlertAIReset {
		p := map[string]string{"claude": "Claude", "codex": "Codex", "antigravity": "Antigravity"}[r.Target]
		w := d.text("5 giờ", "5 hours")
		if r.Metric == "week" {
			w = d.text("Tuần", "Week")
		}
		return fmt.Sprintf("%s · %s", p, w)
	}
	return ""
}
