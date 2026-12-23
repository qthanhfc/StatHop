// Package applog keeps a small local activity log. It records what happened and
// whether it worked, never the text, file names, links, keys or pairing codes
// that were involved.
package applog

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

const (
	FileName  = "stathop.log"
	CrashName = "stathop-crash.log"
	maxSize   = 1 << 20
	maxValue  = 300
	kept      = 2
)

// Discard is used before a log is opened and when it cannot be written.
var Discard = slog.New(slog.DiscardHandler)

type file struct {
	mu   sync.Mutex
	dir  string
	max  int64
	out  *os.File
	size int64
}

// Open starts appending to stathop.log in dir. Two older files of up to 1 MiB
// each are kept beside it.
func Open(dir string) (*slog.Logger, io.Closer, error) { return open(dir, maxSize) }

func open(dir string, limit int64) (*slog.Logger, io.Closer, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Discard, nil, err
	}
	f := &file{dir: dir, max: limit}
	if err := f.reopen(); err != nil {
		return Discard, nil, err
	}
	return slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{ReplaceAttr: clean})), f, nil
}

// OpenCrash returns the file that receives the trace of an unexpected exit.
func OpenCrash(dir string) (*os.File, error) {
	path := filepath.Join(dir, CrashName)
	mode := os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > maxSize {
		mode = os.O_TRUNC
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|mode, 0600)
}

func (f *file) reopen() error {
	out, err := os.OpenFile(filepath.Join(f.dir, FileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	info, err := out.Stat()
	if err != nil {
		out.Close()
		return err
	}
	f.out, f.size = out, info.Size()
	return nil
}

func (f *file) older(n int) string {
	return filepath.Join(f.dir, fmt.Sprintf("stathop.%d.log", n))
}

func (f *file) Write(line []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.out == nil {
		return 0, os.ErrClosed
	}
	if f.size > 0 && f.size+int64(len(line)) > f.max {
		f.out.Close()
		f.out = nil
		_ = os.Remove(f.older(kept))
		for n := kept - 1; n > 0; n-- {
			_ = os.Rename(f.older(n), f.older(n+1))
		}
		current := filepath.Join(f.dir, FileName)
		if os.Rename(current, f.older(1)) != nil {
			// Another program may hold the file open. Stay within the limit.
			_ = os.Truncate(current, 0)
		}
		if err := f.reopen(); err != nil {
			return 0, err
		}
	}
	n, err := f.out.Write(line)
	f.size += int64(n)
	return n, err
}

func (f *file) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.out == nil {
		return nil
	}
	err := f.out.Close()
	f.out = nil
	return err
}

func clean(_ []string, attr slog.Attr) slog.Attr {
	if attr.Key == slog.LevelKey || attr.Key == slog.TimeKey {
		return attr
	}
	switch value := attr.Value.Any().(type) {
	case string:
		attr.Value = slog.StringValue(Clean(value))
	case error:
		attr.Value = slog.StringValue(Clean(value.Error()))
	case fmt.Stringer:
		attr.Value = slog.StringValue(Clean(value.String()))
	}
	return attr
}

var private = []struct {
	pattern *regexp.Regexp
	name    string
}{
	{regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"']+`), "<url>"},
	{regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`), "<email>"},
	{regexp.MustCompile(`(?i)(?:\b[a-z]:|\\)\\[^"'<>|:*?\r\n]+`), "<path>"},
	{regexp.MustCompile(`(^|[\s"'(=])/(?:home|Users|root|tmp|var|private|mnt)/[^\s"']+`), "$1<path>"},
}

var longWord = regexp.MustCompile(`[A-Za-z0-9_-]{20,}`)

// Clean removes addresses, paths and long random values from an error message.
func Clean(text string) string {
	for _, rule := range private {
		text = rule.pattern.ReplaceAllString(text, rule.name)
	}
	text = longWord.ReplaceAllStringFunc(text, func(word string) string {
		// Result codes such as "formatted_translation_unavailable" are safe.
		if strings.IndexFunc(word, func(r rune) bool { return unicode.IsDigit(r) || unicode.IsUpper(r) }) < 0 {
			return word
		}
		return "<hidden>"
	})
	if runes := []rune(text); len(runes) > maxValue {
		text = string(runes[:maxValue]) + "…"
	}
	return text
}
