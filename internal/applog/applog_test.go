package applog

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogHidesPrivateValues(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	log, closer, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.Warn("source read failed", "source", "calendar", "error",
		&url.Error{Op: "Get", URL: "https://calendar.example/private-abc123/basic.ics", Err: errors.New("timeout")})
	log.Info("file received", "error", errors.New(`open C:\Users\An\Ảnh gia đình\a b.jpg: denied`), "bytes", 42)
	log.Info("pairing", "note", "code Ab3dEf6hIj9lMn2pQr5tUv for an@example.com at \\\\nas\\share\\x", "device", uint64(3))
	log.Info("text", "result", "formatted_translation_unavailable", "error", errors.New("open /home/an/secret.txt: no such file"))
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	log.Info("after close")
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, private := range []string{"calendar.example", "abc123", "gia đình", "An\\", "a b.jpg", "Ab3dEf", "example.com", "nas", "secret.txt", "after close"} {
		if strings.Contains(text, private) {
			t.Errorf("the log contains %q:\n%s", private, text)
		}
	}
	for _, want := range []string{"source=calendar", "timeout", "bytes=42", "device=3", "formatted_translation_unavailable", "denied", "level=WARN"} {
		if !strings.Contains(text, want) {
			t.Errorf("the log lacks %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "\n") != 4 {
		t.Errorf("expected one line per event:\n%s", text)
	}
}

func TestLogRotatesAndAppends(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		log, closer, err := open(dir, 400)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 20 {
			log.Info("event", "n", i)
		}
		closer.Close()
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("files = %v, %v", entries, err)
	}
	for _, entry := range entries {
		if info, _ := entry.Info(); info.Size() == 0 || info.Size() > 400 {
			t.Errorf("%s has %d bytes", entry.Name(), info.Size())
		}
	}
	if data, _ := os.ReadFile(filepath.Join(dir, FileName)); !strings.Contains(string(data), "n=19") {
		t.Fatal("the newest event is not in the current file")
	}
}

func TestUnavailableFolderKeepsTheAppRunning(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	log, _, err := Open(blocked)
	if err == nil {
		t.Fatal("opening a log inside a file should fail")
	}
	log.Info("still safe to call")
}
