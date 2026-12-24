package overview

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeLog(t *testing.T, now time.Time, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
}

func readLog(t *testing.T, r *TokenReader, now time.Time, roots ...string) TokenLog {
	t.Helper()
	log, ok := r.Read(context.Background(), roots, now)
	if !ok {
		t.Fatal("nothing was read")
	}
	return log
}

func expectUsage(t *testing.T, usage PhoneUsage, session, today, week, requests int64) {
	t.Helper()
	for name, pair := range map[string][2]int64{"session": {*usage.Session, session}, "today": {*usage.Today, today}, "week": {*usage.WeekTokens, week}, "requests": {*usage.Requests, requests}} {
		if pair[0] != pair[1] {
			t.Errorf("%s: got %d, want %d", name, pair[0], pair[1])
		}
	}
}

func claudeLine(id, at string, input int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"usage":{"input_tokens":%d}}}`+"\n", at, id, input)
}

func TestClaudeTokensUseHanoiDatesAndCountEachAnswerOnce(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC) // Friday 09:00 in Hanoi
	dir := t.TempDir()
	writeLog(t, now, filepath.Join(dir, "a", "session.jsonl"), `{"type":"assistant","timestamp":"2026-12-17T18:00:00Z","message":{"id":"one","usage":{"input_tokens":100,"cache_creation_input_tokens":30}}}
{"type":"assistant","timestamp":"2026-12-17T18:00:05Z","message":{"id":"one","usage":{"output_tokens":50,"cache_read_input_tokens":20}}}
{"type":"assistant","_audit_timestamp":"2026-12-17T16:59:00Z","message":{"id":"two","usage":{"input_tokens":10}}}
{"type":"assistant","timestamp":"2026-12-13T16:59:00Z","message":{"id":"old","usage":{"input_tokens":123}}}
{"type":"assistant","timestamp":"2026-12-18T01:00:00Z","message":{"id":"invalid","usage":{"input_tokens":-10}}}
{"type":"assistant","timestamp":"2026-12-18T01:00:00Z","message":{"id":"local","usage":{"input_tokens":0}}}
{"type":"assistant","message":{"id":"undated","usage":{"input_tokens":123}}}
{"type":"user","timestamp":"2026-12-18T01:00:00Z","message":{"id":"x","usage":{"input_tokens":5}},"note":"assistant"}
`)
	// A continued session and the audit file repeat answers.
	writeLog(t, now, filepath.Join(dir, "b", "audit.jsonl"), claudeLine("one", "2026-12-17T18:00:00Z", 100)+claudeLine("three", "2026-12-18T00:30:00Z", 7))
	// Files of a project that an agent worked on are not sessions.
	writeLog(t, now, filepath.Join(dir, "a", "node_modules", "x.jsonl"), claudeLine("four", "2026-12-18T00:30:00Z", 1000))
	log := readLog(t, NewClaudeTokenReader(), now, dir, filepath.Join(dir, "missing"))
	if log.Files != 2 || log.Skipped != 0 {
		t.Fatal(log.Files, log.Skipped)
	}
	expectUsage(t, log.usage(now, 0), 7, 207, 217, 3)
	// Tomorrow starts at zero, the week goes on, and Monday clears it.
	expectUsage(t, log.usage(now.Add(24*time.Hour), 0), 0, 0, 217, 3)
	expectUsage(t, log.usage(now.Add(3*24*time.Hour), 0), 0, 0, 0, 0)
}

func TestTokenReaderFollowsGrowingFiles(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	r := NewClaudeTokenReader()
	if _, ok := r.Read(context.Background(), []string{dir}, now); ok {
		t.Fatal("a missing source was reported as zero")
	}
	// A pasted picture makes a line that is longer than any buffer.
	picture := `{"type":"user","message":{"content":"` + strings.Repeat("A", 6<<20) + `"}}` + "\n"
	first := claudeLine("one", "2026-12-18T01:00:00Z", 5) + picture + claudeLine("two", "2026-12-18T01:01:00Z", 6)
	unfinished := claudeLine("three", "2026-12-18T01:02:00Z", 7)
	writeLog(t, now, path, first+unfinished[:40])
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 11, 11, 11, 2)
	if offset := r.files[path].offset; offset != int64(len(first)) {
		t.Fatal(offset, len(first))
	}
	writeLog(t, now, path, first+unfinished)
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 18, 18, 18, 3)
	writeLog(t, now, path, first+strings.TrimSpace(unfinished)) // No line break at the end.
	expectUsage(t, readLog(t, NewClaudeTokenReader(), now, dir).usage(now, 0), 18, 18, 18, 3)
	// A shorter file is another one.
	writeLog(t, now, path, claudeLine("four", "2026-12-18T01:00:00Z", 9))
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 9, 9, 9, 1)

	// When time runs out, the next call goes on.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := r.Read(ctx, []string{dir}, now); ok {
		t.Fatal("an unfinished reading was used")
	}
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 9, 9, 9, 1)
	os.Remove(path)
	if _, ok := r.Read(context.Background(), []string{dir}, now); ok || len(r.files) != 0 {
		t.Fatal("a deleted file was kept")
	}
	// A broken neighbor does not hide the others.
	writeLog(t, now, path, "not json\n"+claudeLine("five", "2026-12-18T01:00:00Z", 3))
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 3, 3, 3, 1)
	writeLog(t, now.AddDate(0, 0, -20), path, claudeLine("six", "2026-11-28T01:00:00Z", 3))
	expectUsage(t, readLog(t, NewClaudeTokenReader(), now, dir).usage(now, 0), 0, 0, 0, 0)
}

func TestCurrentSession(t *testing.T) {
	at := func(text string) time.Time {
		value, err := time.Parse("02 15:04", text)
		if err != nil {
			t.Fatal(err)
		}
		return time.Date(2026, 12, value.Day(), value.Hour(), value.Minute(), 0, 0, time.UTC)
	}
	log := TokenLog{Updated: at("18 10:00"), recent: []tokenEvent{{at: at("18 01:00"), tokens: 1}, {at: at("18 05:59"), tokens: 10},
		{at: at("18 06:00"), tokens: 100}, {at: at("18 09:00"), tokens: 1000}}}
	for _, test := range []struct {
		now, reset string
		want       int64
	}{
		{"18 10:00", "", 1100},         // The second session began at 06:00.
		{"18 05:59", "", 11},           // The first one is not over.
		{"18 11:00", "", 0},            // Over, and nothing since.
		{"18 10:00", "18 10:30", 1110}, // The provider knows better: since 05:30.
		{"18 10:00", "18 13:00", 1000}, // Since 08:00.
		{"18 10:00", "18 08:30", 1000}, // It ended at 08:30, so a new one runs.
		{"18 10:00", "18 09:30", 0},    // It ended, and nothing was used since.
		{"18 10:00", "25 10:00", 1100}, // Not a time of a 5-hour session.
	} {
		var reset int64
		if test.reset != "" {
			reset = at(test.reset).Unix()
		}
		if got := log.session(at(test.now), reset); got != test.want {
			t.Errorf("now %s reset %q: got %d, want %d", test.now, test.reset, got, test.want)
		}
	}
}

func codexLine(at string, total, last int) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":1,"total_tokens":%d},"last_token_usage":{"total_tokens":%d}},"rate_limits":{}}}`+"\n", at, total, last)
}

func TestCodexTokensCountEachAnswerOnce(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	parent := `{"timestamp":"2026-12-17T01:00:00Z","type":"session_meta","payload":{"id":"p"}}` + "\n" +
		`{"timestamp":"2026-12-17T01:00:01Z","type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{}}}` + "\n" +
		codexLine("2026-12-17T01:00:02Z", 100, 100) +
		codexLine("2026-12-17T01:00:03Z", 100, 100) + // Repeated after a rate limit update.
		codexLine("2026-12-18T01:00:00Z", 250, 150)
	path := filepath.Join(dir, "sessions", "2026", "12", "17", "rollout-a.jsonl")
	writeLog(t, now, path, parent)
	r := NewCodexTokenReader()
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 150, 150, 250, 2)
	// The running total goes on in the next reading.
	writeLog(t, now, path, parent+codexLine("2026-12-18T01:30:00Z", 250, 150)+codexLine("2026-12-18T01:31:00Z", 280, 30))
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 180, 180, 280, 3)
	// A fork repeats its parent with new times, all at once. An archive is a copy.
	writeLog(t, now, filepath.Join(dir, "sessions", "2026", "12", "18", "rollout-b.jsonl"),
		`{"timestamp":"2026-12-18T01:40:00.000Z","type":"session_meta","payload":{"id":"f","forked_from_id":"p"}}`+"\n"+
			codexLine("2026-12-18T01:40:00.100Z", 100, 100)+codexLine("2026-12-18T01:40:00.900Z", 250, 150)+codexLine("2026-12-18T01:40:20Z", 290, 40))
	writeLog(t, now, filepath.Join(dir, "archived_sessions", "rollout-a.jsonl"), parent)
	expectUsage(t, readLog(t, r, now, dir).usage(now, 0), 220, 220, 320, 4)
}

func TestTokenLogCompletesTheAccountTotals(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	log := TokenLog{Updated: now, days: map[string]tokenTotals{"2026-12-18": {50, 2}, "2026-12-17": {70, 3}}, recent: []tokenEvent{{at: now.Add(-time.Hour), tokens: 50}}}
	day := func(date string, tokens int64) Daily { return Daily{date, &tokens} }
	used := 10.0
	codex := Codex{Updated: now, Plan: "Business", Primary: &Limit{Used: &used, Minutes: 300, Reset: now.Add(4 * time.Hour).Unix()}}
	local := LocalPhoneAI{CodexTokens: log}

	// A Business workspace has no totals of its own.
	usage := (PhoneAI{}).WithCodex(codex, now).WithLocalUsage(local, now).Codex
	expectUsage(t, usage, 50, 50, 120, 5)
	if usage.Plan != "Business" || usage.FiveHours == nil {
		t.Fatal(usage)
	}
	// The account also counts other computers, but is behind today.
	codex.Daily = []Daily{day("2026-12-17", 900), day("2026-12-18", 20)}
	expectUsage(t, (PhoneAI{}).WithCodex(codex, now).WithLocalUsage(local, now).Codex, 50, 50, 920, 5)

	// Old readings disappear, except what still belongs to this week.
	last := (PhoneAI{}).WithLocalUsage(local, now)
	later := (PhoneAI{}).WithLocalUsage(local, now.Add(time.Hour)).WithLastUsage(last, now.Add(time.Hour)).Codex
	if later.Session != nil || later.Today == nil || later.Requests == nil {
		t.Fatal(later)
	}
	if next := (PhoneAI{}).WithLastUsage(last, now.Add(4*24*time.Hour)).Codex; next.WeekTokens != nil || next.Requests != nil {
		t.Fatal(next)
	}
}

func TestSessionFilesComeBeforeTheMonitoredSession(t *testing.T) {
	now := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	c := &ClaudeCollector{dailyTokens: map[string]int64{"2026-12-18": 5}, stats: ClaudeStats{Updated: now}}
	local := LocalPhoneAI{ClaudeTokens: TokenLog{Updated: now, days: map[string]tokenTotals{"2026-12-18": {50, 2}}}}
	if usage := (PhoneAI{}).WithLocalUsage(local, now).WithCollector(c, now).Claude; *usage.Today != 50 || *usage.WeekTokens != 50 {
		t.Fatal(*usage.Today, *usage.WeekTokens)
	}
	if usage := (PhoneAI{}).WithCollector(c, now).Claude; *usage.Today != 5 {
		t.Fatal(*usage.Today)
	}
}

func TestCodexPlanNames(t *testing.T) {
	for id, want := range map[string]string{
		"team": "Business", "business": "Business", "self_serve_business_usage_based": "Business", "self_serve_business_prolite": "Business",
		"plus": "Plus", "pro": "Pro", "prolite": "Pro", "free": "Free", "go": "Go", "enterprise": "Enterprise", "enterprise_cbp_usage_based": "Enterprise",
		"edu": "Edu", "edu_plus": "Edu Plus", "Team": "Business", "unknown": "", "": "", "<b>": "B", strings.Repeat("x", 60): "",
	} {
		if got := codexPlan(id); got != want {
			t.Errorf("%q: got %q, want %q", id, got, want)
		}
	}
}

func TestZeroIsOnlyShownWhenTheProviderAgrees(t *testing.T) {
	now := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	quota := func(five, week float64) PhoneUsage {
		return PhoneUsage{Updated: now, FiveHours: &PhoneLimit{Used: &five, Reset: now.Add(2 * time.Hour).Unix()}, Week: &PhoneLimit{Used: &week}}
	}
	empty := TokenLog{Updated: now}
	read := func(local LocalPhoneAI) PhoneUsage { return (PhoneAI{}).WithLocalUsage(local, now).Claude }
	none := func(usage PhoneUsage) bool {
		return usage.Session == nil && usage.Today == nil && usage.WeekTokens == nil && usage.Requests == nil
	}

	// Everything ran in the cloud.
	cloud := read(LocalPhoneAI{ClaudeQuota: quota(46, 59), ClaudeTokens: empty})
	if !none(cloud) || !cloud.Elsewhere || cloud.FiveHours == nil {
		t.Fatal(cloud)
	}
	expectUsage(t, read(LocalPhoneAI{ClaudeQuota: quota(0, 0), ClaudeTokens: empty}), 0, 0, 0, 0)
	// The limits arrive after the session files, and must not leave a zero behind.
	early := read(LocalPhoneAI{ClaudeTokens: empty})
	if !none(early) || early.Elsewhere {
		t.Fatal(early)
	}
	zero := int64(0)
	before := PhoneAI{Claude: PhoneUsage{Updated: now, Session: &zero, Today: &zero, WeekTokens: &zero, Requests: &zero}}
	if kept := (PhoneAI{Claude: cloud}).WithLastUsage(before, now).Claude; !none(kept) || !kept.Elsewhere {
		t.Fatal(kept)
	}
	// This PC was used on Monday, and the cloud today.
	mixed := TokenLog{Updated: now, days: map[string]tokenTotals{"2026-12-21": {70, 3}}}
	usage := read(LocalPhoneAI{ClaudeQuota: quota(46, 59), ClaudeTokens: mixed})
	if usage.Session != nil || usage.Today != nil || *usage.WeekTokens != 70 || *usage.Requests != 3 || usage.Elsewhere {
		t.Fatal(usage)
	}
	if kept := (PhoneAI{Claude: usage}).WithLastUsage(before, now).Claude; kept.Session != nil || kept.Today != nil {
		t.Fatal(kept)
	}
	// Codex reports totals of the account, so there is something to show.
	tokens, used := int64(900), 40.0
	codex := Codex{Updated: now, Secondary: &Limit{Used: &used, Minutes: 10080}, Daily: []Daily{{"2026-12-22", &tokens}}}
	if got := (PhoneAI{}).WithCodex(codex, now).WithLocalUsage(LocalPhoneAI{CodexTokens: empty}, now).Codex; got.Elsewhere || *got.WeekTokens != 900 || got.Requests != nil {
		t.Fatal(got)
	}
}
