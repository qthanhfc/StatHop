package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWindowsEditorVerifiesTargetContentAndExactRange(t *testing.T) {
	production, _, found := strings.Cut(windowsEditorScript, "\n[Console]::WriteLine(")
	if !found {
		t.Fatal("editor protocol boundary missing")
	}
	fixture, err := os.ReadFile("testdata/editor_guards_windows.ps1")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "editor-guards.ps1")
	// Windows PowerShell 5.1 needs a BOM to read Vietnamese source as UTF-8.
	if err := os.WriteFile(path, []byte("\xef\xbb\xbf"+production+"\n"+string(fixture)), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	program := filepath.Join(os.Getenv("WINDIR"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	command := exec.CommandContext(ctx, program, "-NoLogo", "-NoProfile", "-NonInteractive", "-MTA", "-ExecutionPolicy", "Bypass", "-File", path)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "guards passed") {
		t.Fatalf("editor guard fixture: %v\n%s", err, output)
	}
}

func TestWindowsEditorWorkerStartsAndRejectsUnknownInsertions(t *testing.T) {
	tracker := new(windowsEditTracker)
	t.Cleanup(tracker.Close)
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	// PowerShell can take longer than one request may wait on a busy computer.
	// That stopped the release of v1.0.1. The next request starts it again.
	var reply editorReply
	for range 4 {
		if reply = tracker.request(map[string]any{"command": "ping"}); reply.Status == "ready" {
			break
		}
	}
	if reply.Status != "ready" {
		t.Fatalf("PowerShell UI Automation worker did not start: %+v", reply)
	}
	if reply := tracker.request(map[string]any{"command": "select", "id": "unknown"}); reply.Status != "changed" {
		t.Fatalf("unknown insertion = %+v", reply)
	}
	tracker.closed = true
	tracker.stop()
	if reply := tracker.request(map[string]any{"command": "ping"}); reply.Status != "unsupported" {
		t.Fatalf("closed worker restarted: %+v", reply)
	}
}
