package overview

import (
	"encoding/json"
	"io"
	"os"
	"time"
)

var hanoiTime = time.FixedZone("GMT+7", 7*60*60)

type PhoneDashboard struct {
	Layout          *DashboardLayoutVersion `json:"layout,omitempty"`
	HostSampleAgeMS *int64                  `json:"hostSampleAgeMs,omitempty"`
	Host            PhoneHost               `json:"host"`
	Weather         *PhoneWeather           `json:"weather,omitempty"`
	Location        *DashboardLocation      `json:"location,omitempty"`
	AI              PhoneAI                 `json:"ai"`
	VPS             *PhoneVPS               `json:"vps,omitempty"`
	VPSList         []PhoneVPS              `json:"vpsList,omitempty"`
	// Agenda changes with the calendar page, so the phone knows when to read it.
	Agenda  string         `json:"agenda,omitempty"`
	ExtraAI []PhoneExtraAI `json:"extraAI,omitempty"`
	Display PhoneDisplay   `json:"display"`
	// Style names the current /appearance.css.
	Style string `json:"style,omitempty"`
}

type PhoneHost struct {
	Name          string      `json:"name,omitempty"`
	OS            string      `json:"os,omitempty"`
	Updated       time.Time   `json:"updated,omitzero"`
	CPU           *float64    `json:"cpu,omitempty"`
	Memory        *PhoneSpace `json:"memory,omitempty"`
	Disk          *PhoneSpace `json:"disk,omitempty"`
	DiskName      string      `json:"diskName,omitempty"`
	Down          *float64    `json:"down,omitempty"`
	Up            *float64    `json:"up,omitempty"`
	UptimeSeconds *float64    `json:"uptimeSeconds,omitempty"`
	PhoneSensors
}

type PhoneSensors struct {
	CPUClockGHz       *float64    `json:"cpuClockGHz,omitempty"`
	GPU               *float64    `json:"gpu,omitempty"`
	GPUMemory         *PhoneSpace `json:"gpuMemory,omitempty"`
	Temperature       *float64    `json:"temperature,omitempty"`
	TemperatureSource string      `json:"temperatureSource,omitempty"`
	FanRPM            *float64    `json:"fanRPM,omitempty"`
	FanSource         string      `json:"fanSource,omitempty"`
	GPUReader         string      `json:"-"`
	TemperatureAt     time.Time   `json:"-"`
	TemperatureReader string      `json:"-"`
	FanReader         string      `json:"-"`
}

type PhoneSpace struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type PhoneVPS struct {
	VPSStats
	ID      string `json:"id,omitempty"`
	Label   string `json:"label,omitempty"`
	Offline bool   `json:"offline,omitempty"`
}

type PhoneLimit struct {
	Used  *float64 `json:"used,omitempty"`
	Reset int64    `json:"reset,omitempty"`
}

// PhoneQuotaWindows is present when the provider reports which quota windows apply.
type PhoneQuotaWindows struct {
	FiveHours bool `json:"fiveHours"`
	Week      bool `json:"week"`
}

type PhoneUsage struct {
	Updated      time.Time          `json:"updated,omitzero"`
	Stale        bool               `json:"stale,omitempty"`
	Plan         string             `json:"plan,omitempty"`
	QuotaGroup   string             `json:"quotaGroup,omitempty"`
	QuotaWindows *PhoneQuotaWindows `json:"quotaWindows,omitempty"`
	FiveHours    *PhoneLimit        `json:"fiveHours,omitempty"`
	Week         *PhoneLimit        `json:"week,omitempty"`
	Today        *int64             `json:"today,omitempty"`
	WeekTokens   *int64             `json:"weekTokens,omitempty"`
	Requests     *int64             `json:"requests,omitempty"`
}

func (usage PhoneUsage) HasMetrics() bool {
	return usage.FiveHours != nil || usage.Week != nil || usage.QuotaWindows != nil ||
		usage.Today != nil || usage.WeekTokens != nil || usage.Requests != nil
}

type PhoneAI struct {
	Claude      PhoneUsage `json:"claude"`
	Codex       PhoneUsage `json:"codex"`
	Antigravity PhoneUsage `json:"antigravity"`
}

func HanoiUsageDates(now time.Time) (today, monday string) {
	now = now.In(hanoiTime)
	daysSinceMonday := (int(now.Weekday()) + 6) % 7
	return now.Format(time.DateOnly), now.AddDate(0, 0, -daysSinceMonday).Format(time.DateOnly)
}

func (out *PhoneUsage) addCodex(data Codex, now time.Time) {
	if data.Updated.IsZero() || now.Sub(data.Updated) > 3*time.Minute {
		return
	}
	today, monday := HanoiUsageDates(now)
	if data.Updated.After(out.Updated) {
		out.Updated = data.Updated
	}
	if data.Plan != "" {
		out.Plan = data.Plan
	}
	for _, l := range []*Limit{data.Primary, data.Secondary} {
		if l == nil || l.Used == nil {
			continue
		}
		limit := &PhoneLimit{Used: l.Used, Reset: l.Reset}
		switch l.Minutes {
		case 300:
			out.FiveHours = limit
		case 10080:
			out.Week = limit
		}
	}
	var week int64
	var known, duplicate bool
	days := make(map[string]bool)
	for _, day := range data.Daily {
		if _, err := time.Parse(time.DateOnly, day.StartDate); err != nil ||
			day.StartDate < monday || day.StartDate > today || day.Tokens == nil || *day.Tokens < 0 || *day.Tokens > 1e15 {
			continue
		}
		if days[day.StartDate] {
			duplicate = true
			continue
		}
		days[day.StartDate] = true
		if day.StartDate == today {
			out.Today = day.Tokens
		}
		week += *day.Tokens
		known = true
	}
	if known && !duplicate {
		out.WeekTokens = &week
	}
}

// ReadPhoneAI reads only a dashboard snapshot written by the desktop user or
// their metrics exporter. The schema contains no credentials or request bodies.
func ReadPhoneAI(file string, now time.Time) PhoneAI {
	var out PhoneAI
	if !readPhoneJSON(file, 32<<10, &out) {
		return PhoneAI{}
	}
	for _, p := range []*PhoneUsage{&out.Claude, &out.Codex, &out.Antigravity} {
		age := now.Sub(p.Updated)
		if age < -time.Minute || age > 15*time.Minute {
			*p = PhoneUsage{}
			continue
		}
		if len(p.Plan) > 40 {
			p.Plan = ""
		}
		if len(p.QuotaGroup) > 80 {
			p.QuotaGroup = ""
		}
		for _, limit := range []**PhoneLimit{&p.FiveHours, &p.Week} {
			if l := *limit; l != nil && (l.Used == nil || *l.Used < 0 || *l.Used > 1000) {
				*limit = nil
			}
		}
		for _, count := range []**int64{&p.Today, &p.WeekTokens, &p.Requests} {
			if *count != nil && (**count < 0 || **count > 1e15) {
				*count = nil
			}
		}
	}
	return out
}

func readPhoneJSON(path string, maxSize int, dst any) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, int64(maxSize)+1))
	return err == nil && len(body) <= maxSize && json.Unmarshal(body, dst) == nil
}

func (out *PhoneUsage) fillMissing(data PhoneUsage) {
	if out.FiveHours == nil && out.Week == nil && out.QuotaWindows == nil {
		out.QuotaGroup = data.QuotaGroup
	}
	if out.QuotaGroup == data.QuotaGroup {
		if out.QuotaWindows == nil {
			out.QuotaWindows = data.QuotaWindows
		}
		if out.FiveHours == nil && (out.QuotaWindows == nil || out.QuotaWindows.FiveHours) {
			out.FiveHours = data.FiveHours
		}
		if out.Week == nil && (out.QuotaWindows == nil || out.QuotaWindows.Week) {
			out.Week = data.Week
		}
	}
	if out.Plan == "" {
		out.Plan = data.Plan
	}
	if out.Today == nil {
		out.Today = data.Today
	}
	if out.WeekTokens == nil {
		out.WeekTokens = data.WeekTokens
	}
	if out.Requests == nil {
		out.Requests = data.Requests
	}
	if data.Updated.After(out.Updated) {
		out.Updated = data.Updated
	}
}

type LocalPhoneAI struct {
	ClaudeQuota    PhoneUsage
	ClaudeSessions PhoneUsage
	Antigravity    PhoneUsage
}

func (ai PhoneAI) WithLocalUsage(local LocalPhoneAI, now time.Time) PhoneAI {
	if now.Sub(local.ClaudeQuota.Updated) <= 25*time.Minute {
		ai.Claude.fillMissing(local.ClaudeQuota)
	}
	today, monday := HanoiUsageDates(now)
	sessions := local.ClaudeSessions
	localDate := sessions.Updated.In(hanoiTime).Format(time.DateOnly)
	if localDate != today {
		sessions.Today, sessions.Requests = nil, nil
	}
	if localDate >= monday && localDate <= today {
		ai.Claude.fillMissing(sessions)
	}
	if now.Sub(local.Antigravity.Updated) <= 3*time.Minute {
		ai.Antigravity.fillMissing(local.Antigravity)
	}
	return ai
}

// WithLastUsage keeps confirmed values across incomplete reads. Calendar
// totals only carry over within their own period.
func (ai PhoneAI) WithLastUsage(last PhoneAI, now time.Time) PhoneAI {
	today, monday := HanoiUsageDates(now)
	ai.Claude = retainPhoneUsage(ai.Claude, last.Claude, today, monday)
	ai.Codex = retainPhoneUsage(ai.Codex, last.Codex, today, monday)
	ai.Antigravity = retainPhoneUsage(ai.Antigravity, last.Antigravity, today, monday)
	return ai
}

func retainPhoneUsage(current, last PhoneUsage, today, monday string) PhoneUsage {
	last.clearOldTotals(today, monday)
	if current.Updated.Before(last.Updated) {
		return last
	}
	current.clearOldTotals(today, monday)
	current.fillMissing(last)
	return current
}

func (usage *PhoneUsage) clearOldTotals(today, monday string) {
	day := usage.Updated.In(hanoiTime).Format(time.DateOnly)
	if day != today {
		usage.Today, usage.Requests = nil, nil
	}
	if day < monday || day > today {
		usage.WeekTokens = nil
	}
}

func (ai PhoneAI) WithCollectors(codex Codex, claude *ClaudeCollector, now time.Time) PhoneAI {
	ai.Codex.addCodex(codex, now)
	if claude != nil {
		claude.addPhoneUsage(&ai.Claude, now)
	}
	return ai
}
