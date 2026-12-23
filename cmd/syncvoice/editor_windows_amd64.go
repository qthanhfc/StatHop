package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"syncvoice/internal/receiver"
)

//go:embed editor_windows.ps1
var windowsEditorScript string

type editorReply struct {
	Status string `json:"status"`
	ID     string `json:"id"`
	Text   string `json:"text"`
}

type windowsEditTracker struct {
	mu      sync.Mutex
	command *exec.Cmd
	input   io.WriteCloser
	replies chan editorReply
	closed  bool
}

func newWindowsEditTracker() *windowsEditTracker {
	tracker := new(windowsEditTracker)
	go func() {
		tracker.mu.Lock()
		defer tracker.mu.Unlock()
		tracker.request(map[string]any{"command": "ping"})
	}()
	return tracker
}

func (t *windowsEditTracker) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.stop()
}

func (t *windowsEditTracker) stop() {
	if t.input != nil {
		t.input.Close()
	}
	if t.command != nil && t.command.Process != nil {
		t.command.Process.Kill()
	}
	t.command, t.input, t.replies = nil, nil, nil
}

func (t *windowsEditTracker) start() bool {
	if t.closed {
		return false
	}
	program := filepath.Join(os.Getenv("WINDIR"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	// Load the embedded script over stdin to stay within Windows' command line limit.
	const bootstrap = `& ([scriptblock]::Create([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::ReadLine()))))`
	command := exec.Command(program, "-NoLogo", "-NoProfile", "-NonInteractive", "-MTA", "-Command", bootstrap)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	command.Stderr = io.Discard
	input, err := command.StdinPipe()
	if err != nil {
		return false
	}
	output, err := command.StdoutPipe()
	if err != nil {
		input.Close()
		return false
	}
	if err := command.Start(); err != nil {
		input.Close()
		output.Close()
		return false
	}
	replies := make(chan editorReply, 1)
	t.command, t.input, t.replies = command, input, replies
	go func() {
		if _, err := io.WriteString(input, base64.StdEncoding.EncodeToString([]byte(windowsEditorScript))+"\n"); err != nil {
			input.Close()
		}
	}()
	go func() {
		defer close(replies)
		defer command.Wait()
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		for scanner.Scan() {
			var reply editorReply
			if json.Unmarshal(scanner.Bytes(), &reply) != nil {
				return
			}
			replies <- reply
		}
	}()
	select {
	case reply, ok := <-replies:
		if ok && reply.Status == "ready" {
			return true
		}
	case <-time.After(4 * time.Second):
	}
	t.stop()
	return false
}

// request is called with t.mu held. A failed worker is discarded rather than replaying a selection.
func (t *windowsEditTracker) request(request map[string]any) editorReply {
	if t.command == nil && !t.start() {
		return editorReply{Status: "unsupported"}
	}
	if json.NewEncoder(t.input).Encode(request) != nil {
		t.stop()
		return editorReply{Status: "unsupported"}
	}
	select {
	case reply, ok := <-t.replies:
		if ok {
			return reply
		}
	case <-time.After(3 * time.Second):
	}
	t.stop()
	return editorReply{Status: "unsupported"}
}

func (t *windowsEditTracker) focusedImageEditor() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	reply := t.request(map[string]any{"command": "image-target"})
	if reply.Status != "focused" {
		return ""
	}
	return reply.ID
}

func (t *windowsEditTracker) Insert(text string) (receiver.Delivery, *receiver.InsertionEditor) {
	t.mu.Lock()
	defer t.mu.Unlock()
	focus := foregroundFocus()
	if focus == 0 || modifierHeld() {
		return receiver.NoFocus, nil
	}
	capture := t.request(map[string]any{"command": "capture"})
	if foregroundFocus() != focus {
		return receiver.NoFocus, nil
	}
	result := typeText(text)
	if result != receiver.Sent || capture.Status != "captured" {
		return result, nil
	}
	commit := t.request(map[string]any{"command": "commit", "id": capture.ID, "text": text})
	if commit.Status != "tracked" {
		return result, nil
	}
	return result, &receiver.InsertionEditor{
		Replace: func(ctx context.Context, replacement string) receiver.EditOutcome {
			return t.edit(ctx, capture.ID, replacement, false)
		},
		Undo: func(ctx context.Context) receiver.EditOutcome {
			return t.edit(ctx, capture.ID, "", true)
		},
	}
}

func (t *windowsEditTracker) edit(ctx context.Context, id, replacement string, undo bool) receiver.EditOutcome {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ctx.Err() != nil || modifierHeld() {
		return receiver.EditNoFocus
	}
	focus := foregroundFocus()
	selected := t.request(map[string]any{"command": "select", "id": id})
	if selected.Status != "selected" {
		switch selected.Status {
		case "no_focus":
			return receiver.EditNoFocus
		case "changed":
			return receiver.EditChanged
		default:
			return receiver.EditUnsupported
		}
	}
	if ctx.Err() != nil || focus == 0 || foregroundFocus() != focus || modifierHeld() {
		return receiver.EditNoFocus
	}
	if undo {
		replacement = selected.Text
	}
	result := receiver.Sent
	if replacement == "" {
		// Delete a verified selected range with one key; never count Backspaces or send Ctrl+Z.
		inputs := []input{{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: 0x08}},
			{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: 0x08, flags: keyEventUp}}}
		inserted := sendKeyboardInputs(inputs)
		if inserted == 0 {
			result = receiver.Blocked
		} else if inserted != len(inputs) {
			result = receiver.Uncertain
		}
	} else {
		result = typeText(replacement)
	}
	if result == receiver.NoFocus {
		return receiver.EditNoFocus
	}
	if result == receiver.Blocked {
		return receiver.EditBlocked
	}
	if result != receiver.Sent {
		return receiver.EditUncertain
	}
	finished := t.request(map[string]any{"command": "finish", "id": id, "text": replacement, "undo": undo})
	if finished.Status != "applied" {
		return receiver.EditUncertain
	}
	return receiver.EditApplied
}
