package overview

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClaudeDesktopQuota(t *testing.T) {
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	file := filepath.Join(t.TempDir(), "plan-usage-history.json")
	write := func(contents string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(fmt.Sprintf(`{"version":2,"samples":[
		{"t":%d,"org":"active-org","u":{"fh":0,"sd":85}},
		{"t":%d,"org":"active-org","u":{"fh":3,"sd":90}},
		{"t":%d,"org":"active-org","u":{"fh":99,"sd":99}},
		{"t":%d,"org":"other-org","u":{"fh":100,"sd":100}}
	]}`, now.Add(-time.Minute).UnixMilli(), now.Add(-2*time.Minute).UnixMilli(), now.Add(3*time.Minute).UnixMilli(), now.UnixMilli()))
	quota := readClaudeDesktopQuota(file, "active-org", now)
	assertUsed(t, quota.FiveHours, 0)
	assertUsed(t, quota.Week, 85)
	if quota.Week.Reset != 0 || quota.Today != nil || quota.Plan != "" {
		t.Fatalf("Claude cache supplied unexpected fields: %+v", quota)
	}
	if stale := readClaudeDesktopQuota(file, "active-org", now.Add(time.Hour)); stale.FiveHours != nil || stale.Week != nil {
		t.Fatalf("stale Claude quota shown: %+v", stale)
	}
	write(fmt.Sprintf(`{"version":2,"samples":[{"t":%d,"u":{"fh":-1,"sd":0}}]}`, now.UnixMilli()))
	quota = readClaudeDesktopQuota(file, "", now)
	if quota.FiveHours != nil {
		t.Fatalf("invalid 5h data accepted: %+v", quota.FiveHours)
	}
	assertUsed(t, quota.Week, 0)
}

func TestClaudeCLIQuotaUsesAllModelsAndUTCReset(t *testing.T) {
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, time.UTC)
	data := []byte(`{"local_command":"usage","num_turns":0,"result":"Current session: 24% used · 4h of 5h · resets Dec 31, 10pm (UTC)\nCurrent week (all models): 90% used · resets Jan 2, 4:30pm (UTC)\nCurrent week (Fable): 29% used · resets Jan 1, 1am (UTC)"}`)
	usage := parseClaudeCLIUsage(data, now)
	assertUsed(t, usage.FiveHours, 24)
	assertUsed(t, usage.Week, 90)
	if usage.FiveHours.Reset != now.Add(time.Hour).Unix() || usage.Week.Reset != time.Date(2027, 1, 2, 16, 30, 0, 0, time.UTC).Unix() {
		t.Fatalf("wrong CLI resets: %+v %+v", usage.FiveHours, usage.Week)
	}
	if got := parseClaudeCLIReset("resets Dec 31, 1pm (UTC)", now, 5*time.Hour); got != 0 {
		t.Fatalf("expired 5h reset was accepted: %d", got)
	}
	if got := parseClaudeCLIUsage([]byte(`{"num_turns":0,"result":"Current session: 99% used"}`), now); got.FiveHours != nil {
		t.Fatal("an ordinary CLI result was accepted as a usage report")
	}
	account := claudeCLIAccount{LoggedIn: true, AuthMethod: "claude.ai", Organization: "active-org", SubscriptionType: "team", PlanTier: "other"}
	if account.plan() != "Team" || !account.matches("active-org") || account.matches("other-org") {
		t.Fatalf("wrong plan or account match: %+v", account)
	}
}

func TestAntigravityQuota(t *testing.T) {
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	data := []byte(`{"status":"SUCCESS","usage":{"input_tokens":0},"command":{"name":"usage","data":{"groups":[
		{"name":"Claude & GPT Models","buckets":[{"window":"5h","remaining_fraction":0}]},
		{"name":"Gemini Models","buckets":[
			{"window":"weekly","remaining_fraction":0.63,"reset_time":"2026-12-25T14:03:20Z"},
			{"window":"5h","remaining_fraction":null}
		]}
	]}}}`)
	quota := parseAntigravityQuota(data, now)
	assertUsed(t, quota.Week, 37)
	if quota.QuotaGroup != "Gemini Models" || quota.FiveHours != nil || quota.Today != nil || quota.Week.Reset != 1798207400 {
		t.Fatalf("Antigravity used the wrong group, window, or reset: %+v", quota)
	}
	if quota.QuotaWindows == nil || !quota.QuotaWindows.FiveHours || !quota.QuotaWindows.Week {
		t.Fatalf("missing percentage was mistaken for an unsupported window: %+v", quota.QuotaWindows)
	}
	data = []byte(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","buckets":[{"window":"5h","remaining_fraction":0},{"window":"weekly","remaining_fraction":1.1}]}]}}}`)
	quota = parseAntigravityQuota(data, now)
	assertUsed(t, quota.FiveHours, 100)
	if quota.Week != nil {
		t.Fatalf("invalid weekly quota accepted: %+v", quota.Week)
	}
	if quota := parseAntigravityQuota([]byte(`{"status":"ERROR"}`), now); !quota.Updated.IsZero() {
		t.Fatalf("an unsuccessful command produced a quota: %+v", quota)
	}
}

func TestAntigravityWeeklyOnlyQuotaReplacesUnsupportedWindow(t *testing.T) {
	now := time.Date(2026, 12, 18, 14, 26, 0, 0, time.UTC)
	data := []byte(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","buckets":[
		{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.8485879898071289,"reset_time":"2026-12-25T14:10:23Z"}
	]}]}}}`)
	current := parseAntigravityQuota(data, now)
	assertUsed(t, current.Week, 15.14120101928711)
	if current.QuotaWindows == nil || current.QuotaWindows.FiveHours || !current.QuotaWindows.Week {
		t.Fatalf("wrong quota windows: %+v", current.QuotaWindows)
	}
	used := 17.0
	last := PhoneAI{Antigravity: PhoneUsage{Updated: now.Add(-time.Minute), QuotaGroup: "Gemini Models", FiveHours: &PhoneLimit{Used: &used}}}
	live := (PhoneAI{}).WithLocalUsage(LocalPhoneAI{Antigravity: current}, now).WithLastUsage(last, now)
	if live.Antigravity.FiveHours != nil || live.Antigravity.QuotaWindows == nil || live.Antigravity.QuotaWindows.FiveHours {
		t.Fatalf("an old 5h quota was shown for a weekly-only account: %+v", live.Antigravity)
	}
	afterFailure := (PhoneAI{}).WithLastUsage(live, now.Add(time.Minute)).Antigravity
	assertUsed(t, afterFailure.Week, 15.14120101928711)
	if afterFailure.QuotaWindows == nil || afterFailure.QuotaWindows.FiveHours || afterFailure.FiveHours != nil {
		t.Fatalf("a failed read lost the announced set of windows: %+v", afterFailure)
	}
}

func TestClaudeSessionUsageUsesHanoiDatesAndDeduplicatesMessages(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	file := filepath.Join(dir, "session.jsonl")
	if err := os.WriteFile(file, []byte(`{"type":"assistant","timestamp":"2026-12-17T18:00:00Z","message":{"id":"one","usage":{"input_tokens":100,"cache_creation_input_tokens":30}}}
{"type":"assistant","timestamp":"2026-12-17T18:00:05Z","message":{"id":"one","usage":{"output_tokens":50,"cache_read_input_tokens":20}}}
{"type":"assistant","_audit_timestamp":"2026-12-17T16:59:00Z","message":{"id":"two","usage":{"input_tokens":10}}}
{"type":"assistant","timestamp":"2026-12-13T16:59:00Z","message":{"id":"old","usage":{"input_tokens":123}}}
{"type":"assistant","timestamp":"2026-12-18T01:00:00Z","message":{"id":"invalid","usage":{"input_tokens":-10}}}
{"type":"assistant","message":{"id":"undated","usage":{"input_tokens":123}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, now, now); err != nil {
		t.Fatal(err)
	}
	usage := readClaudeSessionUsage(context.Background(), []string{dir}, now)
	if usage.Today == nil || *usage.Today != 200 || usage.WeekTokens == nil || *usage.WeekTokens != 210 || usage.Requests == nil || *usage.Requests != 1 {
		t.Fatalf("unexpected Claude session totals: %+v", usage)
	}
	merged := (PhoneAI{}).WithLocalUsage(LocalPhoneAI{ClaudeSessions: usage}, now.Add(24*time.Hour))
	if merged.Claude.Today != nil || merged.Claude.Requests != nil || merged.Claude.WeekTokens == nil {
		t.Fatalf("yesterday's totals survived as today's totals: %+v", merged.Claude)
	}
}

func TestClaudeReturnsZeroTokensWhenLocalLogsHaveNoCurrentActivity(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	if got := readClaudeSessionUsage(context.Background(), []string{dir}, now); got.Today != nil {
		t.Fatal("missing token source was reported as zero usage")
	}
	file := filepath.Join(dir, "session.jsonl")
	if err := os.WriteFile(file, []byte(`{"type":"assistant","timestamp":"2026-12-01T00:00:00Z","message":{"id":"last-week","usage":{"input_tokens":100}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readClaudeSessionUsage(context.Background(), []string{dir}, now)
	if got.Today == nil || *got.Today != 0 || got.WeekTokens == nil || *got.WeekTokens != 0 || got.Requests == nil || *got.Requests != 0 {
		t.Fatalf("expected zero recorded tokens for the current periods: %+v", got)
	}
}

func TestLocalPhoneAILeavesExplicitFieldsInPlace(t *testing.T) {
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	used := 18.0
	other := 70.0
	manual := PhoneAI{Claude: PhoneUsage{Updated: now, Plan: "Max", FiveHours: &PhoneLimit{Used: &used, Reset: 100}}}
	local := LocalPhoneAI{ClaudeQuota: PhoneUsage{Updated: now, FiveHours: &PhoneLimit{Used: &other}, Week: &PhoneLimit{Used: &other}}}
	merged := manual.WithLocalUsage(local, now)
	assertUsed(t, merged.Claude.FiveHours, 18)
	assertUsed(t, merged.Claude.Week, 70)
	if merged.Claude.Plan != "Max" || merged.Claude.FiveHours.Reset != 100 {
		t.Fatalf("existing plan or reset was overwritten: %+v", merged.Claude)
	}
}

func assertUsed(t *testing.T, quota *PhoneLimit, want float64) {
	t.Helper()
	if quota == nil || quota.Used == nil || math.Abs(*quota.Used-want) > 1e-9 {
		t.Fatalf("quota = %+v, want %.1f%% used", quota, want)
	}
}
