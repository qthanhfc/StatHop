package main

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lxn/walk"
	"syncvoice/internal/overview"
)

func TestOverviewDataBehindStudioLoadingView(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &desktop{english: true}
	if err := d.createWindow(walk.IconApplication()); err != nil {
		t.Fatal(err)
	}
	defer disposeWindow(d.window)
	v := &d.dashboard
	v.overview.pins = []string{"Code.exe", "Zalo.exe"}
	v.overview.running = map[string]bool{"code.exe": true}
	d.renderOverviewLanguage()
	d.renderDashboard()
	if v.overview.clock.Text() == "" {
		t.Fatal("overview clock missing")
	}
	if txt := v.overview.apps.Text(); !strings.Contains(txt, "Code.exe  ·  Running") || !strings.Contains(txt, "Zalo.exe  ·  Not running") {
		t.Fatal(txt)
	}
	if !strings.Contains(v.overview.codex.Text(), "No account data yet") {
		t.Fatal("unread account represented incorrectly")
	}
	if hasVisibleStyle(v.backing) || hasVisibleStyle(d.studio.host) || !hasVisibleStyle(d.studio.placeholder) {
		t.Fatal("the loading window should show only the StatHop status")
	}
}

func TestOverviewAppPinNames(t *testing.T) {
	got := parseOverviewPins(`Code.exe, code.exe, C:\secret.exe, invalid, Zalo.exe`)
	if strings.Join(got, ",") != "Code.exe,Zalo.exe" {
		t.Fatalf("unexpected pins: %q", got)
	}
}

func TestPhoneCodexUsageRemainsVisibleDuringRefresh(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &desktop{closing: true}
	o := &d.dashboard.overview
	o.ctx = ctx
	now := time.Now()
	used := 34.0
	o.codexData = overview.Codex{
		Updated: now,
		Plan:    "Plus",
		Primary: &overview.Limit{Used: &used, Minutes: 300},
	}

	d.refreshOverviewCodex()
	d.publishPhoneDashboard(now, overview.PhoneAI{})
	usage := d.phoneDashboard().AI.Codex
	if !o.busy || usage.Plan != "Plus" || usage.FiveHours == nil || *usage.FiveHours.Used != used {
		t.Fatalf("in-flight refresh lost the last Codex usage: %+v", usage)
	}
}

func TestPhoneClaudeAndAntigravityKeepLastCompleteUsage(t *testing.T) {
	d := &desktop{}
	o := &d.dashboard.overview
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	claudeUsed, antigravityUsed := 24.0, 42.0
	tokens := int64(1200)
	weekTokens := int64(3400)
	o.localAI = overview.LocalPhoneAI{
		ClaudeQuota: overview.PhoneUsage{Updated: now, FiveHours: &overview.PhoneLimit{Used: &claudeUsed}},
		Antigravity: overview.PhoneUsage{Updated: now, QuotaGroup: "Gemini Models", Week: &overview.PhoneLimit{Used: &antigravityUsed}},
	}
	supplemental := overview.PhoneAI{Claude: overview.PhoneUsage{Updated: now, Today: &tokens, WeekTokens: &weekTokens}}
	d.publishPhoneDashboard(now, supplemental)

	o.localAI = overview.LocalPhoneAI{}
	d.publishPhoneDashboard(now.Add(4*time.Minute), overview.PhoneAI{})
	usage := d.phoneDashboard().AI
	if usage.Claude.FiveHours == nil || *usage.Claude.FiveHours.Used != claudeUsed || usage.Claude.Today == nil || *usage.Claude.Today != tokens {
		t.Fatalf("missing refresh blanked Claude usage: %+v", usage.Claude)
	}
	if usage.Antigravity.Week == nil || *usage.Antigravity.Week.Used != antigravityUsed || !usage.Antigravity.Updated.Equal(now) {
		t.Fatalf("missing refresh blanked or re-dated Antigravity usage: %+v", usage.Antigravity)
	}

	newTime := now.Add(5 * time.Minute)
	newUsed := 0.0
	o.localAI.Antigravity = overview.PhoneUsage{Updated: newTime, QuotaGroup: "Gemini Models", FiveHours: &overview.PhoneLimit{Used: &newUsed}}
	d.publishPhoneDashboard(newTime, overview.PhoneAI{})
	usage = d.phoneDashboard().AI
	if usage.Antigravity.FiveHours == nil || *usage.Antigravity.FiveHours.Used != newUsed ||
		usage.Antigravity.Week == nil || *usage.Antigravity.Week.Used != antigravityUsed {
		t.Fatalf("a partial result lost the previous weekly usage: %+v", usage.Antigravity)
	}

	newTime = newTime.Add(time.Minute)
	o.localAI.Antigravity = overview.PhoneUsage{Updated: newTime, QuotaGroup: "Claude & GPT Models", FiveHours: &overview.PhoneLimit{Used: &newUsed}}
	d.publishPhoneDashboard(newTime, overview.PhoneAI{})
	usage = d.phoneDashboard().AI
	if usage.Antigravity.FiveHours == nil || *usage.Antigravity.FiveHours.Used != newUsed || usage.Antigravity.Week != nil {
		t.Fatalf("new Antigravity group did not replace old group: %+v", usage.Antigravity)
	}

	d.publishPhoneDashboard(now.Add(24*time.Hour), overview.PhoneAI{})
	claude := d.phoneDashboard().AI.Claude
	if claude.Today != nil || claude.WeekTokens == nil || *claude.WeekTokens != weekTokens {
		t.Fatalf("Claude tokens did not roll over at midnight: %+v", claude)
	}

	d.publishPhoneDashboard(now.AddDate(0, 0, 3), overview.PhoneAI{})
	if week := d.phoneDashboard().AI.Claude.WeekTokens; week != nil {
		t.Fatalf("last week's Claude tokens were displayed as this week's: %d", *week)
	}
}
