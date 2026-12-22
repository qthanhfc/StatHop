package overview

import (
	"math"
	"time"
)

const (
	AlertDisk           = "disk"
	AlertVPSCPU         = "vps-cpu"
	AlertTemperature    = "temperature"
	AlertAIQuota        = "ai-quota"
	AlertAIReset        = "ai-reset"
	AlertVPSUnavailable = "vps-unavailable"
	AlertVPSService     = "vps-service"
)

type AlertRule struct {
	ID, Name, Kind, Target, Metric string
	Threshold                      float64
	HoldSeconds                    int
	Enabled                        bool
}

type AlertSample struct {
	At       time.Time
	Value    float64
	Sequence int64
}

type AlertProgress struct {
	Last, Since time.Time
	Active      bool
	Sequence    int64
}

func (r AlertRule) Valid() bool {
	if r.HoldSeconds < 0 || r.HoldSeconds > 3600 || len(r.Target) > 64 || math.IsNaN(r.Threshold) {
		return false
	}
	percent := r.Threshold >= 1 && r.Threshold < 100
	window := r.Metric == "5h" || r.Metric == "week"
	switch r.Kind {
	case AlertDisk:
		return r.Target == "C:" && r.Metric == "" && percent
	case AlertVPSCPU:
		return r.Target != "" && r.Metric == "" && percent
	case AlertTemperature:
		return r.Target == "cpu" && r.Metric == "" && r.Threshold >= 40 && r.Threshold <= 125
	case AlertAIQuota:
		return (r.Target == "codex" || r.Target == "claude" || r.Target == "antigravity") && window && percent
	case AlertAIReset:
		return (r.Target == "codex" || r.Target == "antigravity") && window && r.Threshold == 0 && r.HoldSeconds == 0
	case AlertVPSUnavailable:
		return r.Target != "" && r.Metric == "" && r.Threshold == 0 && r.HoldSeconds >= 60
	case AlertVPSService:
		return r.Target != "" && r.Threshold == 0 && r.HoldSeconds >= 60 &&
			(r.Metric == "nginx" || r.Metric == "docker" || r.Metric == "postgres" || r.Metric == "redis")
	default:
		return false
	}
}

type AlertResetProgress struct {
	At    time.Time
	End   int64
	Used  float64
	Scope string
}

// Reset needs a newer observation across the prior end, a changed cycle
// and reduced consumption; the wall clock alone never confirms a reset.
func (p *AlertResetProgress) Observe(now, at time.Time, limit *PhoneLimit, scope string) bool {
	if limit == nil || limit.Used == nil || limit.Reset <= at.Unix() || !at.After(p.At) ||
		at.After(now) || now.Sub(at) > 3*time.Minute || math.IsNaN(*limit.Used) || *limit.Used < 0 || *limit.Used > 100 {
		return false
	}
	reset := scope == p.Scope && p.End > p.At.Unix() && p.End > 0 && at.Unix() >= p.End &&
		limit.Reset > p.End && *limit.Used < p.Used && at.Sub(p.At) <= 4*time.Minute
	*p = AlertResetProgress{At: at, End: limit.Reset, Used: *limit.Used, Scope: scope}
	return reset
}

// Observe returns raised/recovered only for a fresh, new sample. Missing and
// stale input break pending continuity but never clear an active alert.
func (p *AlertProgress) Observe(r AlertRule, now time.Time, s AlertSample, maxGap time.Duration) (raised, recovered bool) {
	max := 100.0
	if r.Kind == AlertTemperature {
		max = 150
	}
	if s.At.IsZero() || s.At.After(now) || now.Sub(s.At) > maxGap ||
		math.IsNaN(s.Value) || s.Value < 0 || s.Value > max {
		p.Since = time.Time{}
		return false, false
	}
	if !s.At.After(p.Last) || s.Sequence != 0 && s.Sequence == p.Sequence {
		return false, false
	}
	if s.At.Sub(p.Last) > maxGap {
		p.Since = time.Time{}
	}
	p.Last, p.Sequence = s.At, s.Sequence
	if s.Value <= r.Threshold {
		p.Since = time.Time{}
		wasActive := p.Active
		p.Active = false
		return false, wasActive
	}
	if p.Active {
		return false, false
	}
	if p.Since.IsZero() {
		p.Since = s.At
	}
	if s.At.Sub(p.Since) < time.Duration(r.HoldSeconds)*time.Second {
		return false, false
	}
	p.Active = true
	return true, false
}

func AlertQuiet(now time.Time, enabled bool, start, end int) bool {
	if !enabled || start == end {
		return false
	}
	minute := now.Hour()*60 + now.Minute()
	if start < end {
		return start <= minute && minute < end
	}
	return start <= minute || minute < end
}
