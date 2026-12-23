package overview

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestTokenLogsOfThisWindowsUser(t *testing.T) {
	now := time.Now()
	home, store := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	t.Setenv("LOCALAPPDATA", store)
	at := now.Add(-time.Second).UTC().Format(time.RFC3339Nano)
	writeLog(t, now, filepath.Join(home, "claude", "projects", "D--Work", "a.jsonl"), claudeLine("one", at, 10))
	writeLog(t, now, filepath.Join(home, "roaming", "Claude", "local-agent-mode-sessions", "x", "audit.jsonl"), claudeLine("two", at, 5))
	writeLog(t, now, filepath.Join(store, "Packages", "Claude_abc", "LocalCache", "Roaming", "Claude", "local-agent-mode-sessions", "y", "audit.jsonl"), claudeLine("three", at, 3))
	writeLog(t, now, filepath.Join(home, "codex", "sessions", "2026", "12", "23", "rollout-a.jsonl"), codexLine(at, 40, 40))
	log, ok := NewClaudeTokenReader().Read(context.Background(), ClaudeSessionRoots(), now)
	if !ok {
		t.Fatal(ClaudeSessionRoots())
	}
	if usage := log.usage(now, 0); *usage.Session != 18 || *usage.Requests != 3 {
		t.Error(*usage.Session, *usage.Requests)
	}
	if log, ok = NewCodexTokenReader().Read(context.Background(), CodexSessionRoots(), now); !ok || *log.usage(now, 0).Session != 40 {
		t.Error(ok, CodexSessionRoots())
	}
}
