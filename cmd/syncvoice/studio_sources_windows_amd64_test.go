package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"syncvoice/internal/overview"
)

func TestIndividualSourceChecksCanRunIndependently(t *testing.T) {
	health := []studioSourceEntry{
		{Key: "claude"}, {Key: "codex"}, {Key: "antigravity"}, {Key: "vps:paused", Status: "paused"},
	}
	var check studioSourceCheck
	now := time.Now()
	if !check.begin("claude", health, now) || !check.pending("claude") || check.pending("antigravity") {
		t.Fatalf("Claude check affected another service: %+v", check.Results)
	}
	if !check.begin("antigravity", health, now) || !check.pending("claude") || !check.pending("antigravity") ||
		check.pending("codex") || check.begin("claude", health, now) {
		t.Fatalf("independent check was lost or duplicated: %+v", check.Results)
	}
	check.finish("antigravity", "ok", "", now)
	if !check.pending("claude") || check.pending("antigravity") {
		t.Fatal("Antigravity finished the wrong check")
	}
	if !check.begin("all", health, now) || !check.pending("claude") || !check.pending("codex") ||
		check.pending("vps:paused") || check.begin("codex", health, now) {
		t.Fatalf("check all did not join and reserve the expected jobs: %+v", check.Results)
	}
}

func TestLocalAIReadThrottleIsPerProvider(t *testing.T) {
	now := time.Now()
	var state phoneDashboardState
	ctx := context.Background()
	if !state.claudeRead.start(ctx, now, false) || state.claudeRead.start(ctx, now, true) ||
		!state.antigravityRead.start(ctx, now, true) {
		t.Fatal("a read either duplicated its own job or blocked the other provider")
	}
	state.claudeRead.busy = false
	if state.claudeRead.start(ctx, now.Add(time.Second), false) ||
		!state.claudeRead.start(ctx, now.Add(time.Second), true) {
		t.Fatal("manual and scheduled checks did not honor their own throttling")
	}
}

func TestSourceHealthCountsEachVPSAndKeepsPausedSeparate(t *testing.T) {
	now := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)
	d := &desktop{}
	o := &d.dashboard.overview
	used := 60.0
	o.phoneSnapshot.Store(&overview.PhoneDashboard{AI: overview.PhoneAI{
		Codex: overview.PhoneUsage{Updated: now, FiveHours: &overview.PhoneLimit{Used: &used}},
	}})
	o.sourceReads = map[string]sourceRead{"codex": {OK: false, At: now}}
	o.vps.overviewVPSMonitor = overviewVPSMonitor{
		settings: overviewVPSSettings{Enabled: true, Connection: overview.VPSConnection{SSHHost: "main"}},
		data:     overview.VPSStats{Updated: now},
	}
	o.vpsFleet.extra = []*additionalVPS{
		{id: "offline", overviewVPSMonitor: overviewVPSMonitor{
			settings:  overviewVPSSettings{Enabled: true, Connection: overview.VPSConnection{SSHHost: "offline"}},
			lastError: errors.New("connection unavailable"),
		}},
		{id: "paused", overviewVPSMonitor: overviewVPSMonitor{
			settings: overviewVPSSettings{Connection: overview.VPSConnection{SSHHost: "paused"}},
		}},
	}
	states := make(map[string]string)
	for _, source := range d.sourceHealth(now) {
		states[source.Key] = source.Status
	}
	for id, want := range map[string]string{
		"codex": "stale", "vps:primary": "ok", "vps:offline": "failed", "vps:paused": "paused",
	} {
		if got := states[id]; got != want {
			t.Fatalf("%s: got %q, want %q", id, got, want)
		}
	}
	if len(states) != 8 {
		t.Fatalf("three VPS should give three distinct results: %+v", states)
	}
}

func TestSourceCheckWaitsForVPSAndKeepsOriginalResult(t *testing.T) {
	now := time.Now()
	check := studioSourceCheck{Results: []studioSourceEntry{
		{Key: "codex", Status: "checking"},
		{Key: "vps:alpha", Status: "checking"},
		{Key: "vps:beta", Status: "paused"},
	}}
	check.finish("codex", "ok", "", now)
	if !check.pending("") || check.pending("codex") {
		t.Fatal("the check must wait for the active VPS only")
	}
	check.finish("vps:alpha", "failed", "connection unavailable", now)
	check.finish("vps:alpha", "ok", "", now.Add(time.Minute))
	if check.pending("") || check.Results[1].Status != "failed" ||
		check.Results[1].CheckedAt != now.UnixMilli() || check.Results[2].Status != "paused" {
		t.Fatalf("incorrect batch results: %+v", check.Results)
	}
}

func TestFailedCodexCheckKeepsQuotaTimestampEvenAfterCollectorExpiry(t *testing.T) {
	now := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC)
	d := &desktop{}
	o := &d.dashboard.overview
	used, today := 74.0, int64(253)
	o.codexData = overview.Codex{
		Updated: now,
		Primary: &overview.Limit{Used: &used, Minutes: 300},
		Daily:   []overview.Daily{{StartDate: "2026-12-21", Tokens: &today}},
	}
	d.publishPhoneDashboard(now, overview.PhoneAI{})
	d.recordSourceRead("codex", false, now.Add(time.Minute))
	d.publishPhoneDashboard(now.Add(4*time.Minute), overview.PhoneAI{})
	stale := o.phoneSnapshot.Load().AI.Codex
	if !stale.Stale || stale.FiveHours == nil || *stale.FiveHours.Used != used ||
		stale.Today == nil || *stale.Today != today || !stale.Updated.Equal(now) {
		t.Fatalf("failed read changed the last confirmed usage: %+v", stale)
	}
	d.publishPhoneDashboard(now.Add(25*time.Hour), overview.PhoneAI{})
	if o.phoneSnapshot.Load().AI.Codex.Today != nil {
		t.Fatal("the cache rolled a daily total into the next day")
	}
	later, newUsed := now.Add(26*time.Hour), 0.0
	o.codexData = overview.Codex{Updated: later, Primary: &overview.Limit{Used: &newUsed, Minutes: 300}}
	d.recordSourceRead("codex", true, later)
	d.publishPhoneDashboard(later, overview.PhoneAI{})
	fresh := o.phoneSnapshot.Load().AI.Codex
	if fresh.Stale || fresh.FiveHours == nil || *fresh.FiveHours.Used != 0 || !fresh.Updated.Equal(later) {
		t.Fatalf("a new measurement did not clear stale status: %+v", fresh)
	}
}
