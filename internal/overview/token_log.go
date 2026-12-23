package overview

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// TokenLog adds up what the sessions on this PC used. It covers this week and
// the current session, which may have started on Sunday.
type TokenLog struct {
	Updated time.Time
	days    map[string]tokenTotals
	recent  []tokenEvent // the last hours, in order
	Files   int
	Skipped int // files or folders that Windows did not let StatHop read
}

type tokenTotals struct{ tokens, requests int64 }

type tokenEvent struct {
	id     string // equal in copies of the same answer
	at     time.Time
	tokens int64
	counts claudeTokenCounts
}

const (
	sessionLength = 5 * time.Hour
	tokenHistory  = 4 * sessionLength
	longestLine   = 64 << 20
)

// usage returns the totals at a moment. reset is when the provider starts the
// next 5-hour session, or zero if it does not say.
func (l TokenLog) usage(now time.Time, reset int64) PhoneUsage {
	if l.Updated.IsZero() {
		return PhoneUsage{}
	}
	today, monday := HanoiUsageDates(now)
	var day, week, requests int64
	for date, totals := range l.days {
		if date >= monday && date <= today {
			week += totals.tokens
			requests += totals.requests
		}
		if date == today {
			day = totals.tokens
		}
	}
	session := l.session(now, reset)
	return PhoneUsage{Updated: l.Updated, Session: &session, Today: &day, WeekTokens: &week, Requests: &requests}
}

func (l TokenLog) session(now time.Time, reset int64) (total int64) {
	var start time.Time
	ends := time.Unix(reset, 0)
	known := reset > 0 && ends.After(now) && !ends.After(now.Add(sessionLength+time.Minute))
	if known {
		start = ends.Add(-sessionLength)
	}
	for _, event := range l.recent {
		if event.at.After(now) || known && event.at.Before(start) || !known && reset > 0 && !ends.After(now) && event.at.Before(ends) {
			continue
		}
		// Without a time from the provider, a session starts with the first
		// request after the previous one ended.
		if !known && (start.IsZero() || !event.at.Before(start.Add(sessionLength))) {
			start, total = event.at, 0
		}
		total += event.tokens
	}
	if !known && !now.Before(start.Add(sessionLength)) {
		return 0
	}
	return total
}

// TokenReader remembers how far it has read, because session files grow to many
// megabytes and are read every minute.
type TokenReader struct {
	parse func(*tokenFile, []byte)
	files map[string]*tokenFile
}

type tokenFile struct {
	offset int64
	events []tokenEvent
	codex  codexSession
	seen   bool
}

func NewClaudeTokenReader() *TokenReader { return &TokenReader{parse: parseClaudeTokens} }
func NewCodexTokenReader() *TokenReader  { return &TokenReader{parse: parseCodexTokens} }

// Read follows the session files below the roots. ok is false without any file,
// or when the time ran out. The next call then continues.
func (r *TokenReader) Read(ctx context.Context, roots []string, now time.Time) (log TokenLog, ok bool) {
	_, monday := HanoiUsageDates(now)
	start, _ := time.ParseInLocation(time.DateOnly, monday, hanoiTime)
	oldest := start
	if recent := now.Add(-tokenHistory); recent.Before(oldest) {
		oldest = recent
	}
	if r.files == nil {
		r.files = make(map[string]*tokenFile)
	}
	for _, file := range r.files {
		file.seen = false
	}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					log.Skipped++
				}
				return nil
			}
			if entry.IsDir() {
				// Agents may leave whole projects beside their sessions.
				switch entry.Name() {
				case "node_modules", ".git", ".venv", "venv", "site-packages", "__pycache__":
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) != ".jsonl" || !entry.Type().IsRegular() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				log.Skipped++
				return nil
			}
			log.Files++
			if info.ModTime().Before(oldest) {
				return nil
			}
			file := r.files[path]
			if file == nil || info.Size() < file.offset {
				file = &tokenFile{}
				r.files[path] = file
			}
			file.seen = true
			if info.Size() > file.offset && r.follow(ctx, path, file) != nil && ctx.Err() == nil {
				log.Skipped++
			}
			return ctx.Err()
		})
	}
	if ctx.Err() != nil {
		return TokenLog{}, false
	}
	for path, file := range r.files {
		if !file.seen {
			delete(r.files, path)
		}
	}
	if log.Files == 0 {
		return TokenLog{}, false
	}
	log.Updated = now
	log.add(r.files, oldest, now)
	return log, true
}

// follow reads the lines that were added since the last call. A line that is
// still being written stays for the next one.
func (r *TokenReader) follow(ctx context.Context, path string, file *tokenFile) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(file.offset, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(f, 256<<10)
	var line []byte
	var length int64
	for ctx.Err() == nil {
		part, err := reader.ReadSlice('\n')
		length += int64(len(part))
		// Pictures inside a conversation make very long lines. They are not usage.
		if length <= longestLine {
			line = append(line, part...)
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if json.Valid(line) && length <= longestLine {
				r.parse(file, line)
				file.offset += length
			}
			return nil
		case err != nil:
			return err
		}
		if length <= longestLine {
			r.parse(file, line)
		}
		file.offset += length
		line, length = line[:0], 0
	}
	return ctx.Err()
}

func (l *TokenLog) add(files map[string]*tokenFile, oldest, now time.Time) {
	// Continued and copied sessions repeat earlier answers.
	merged := make(map[string]tokenEvent)
	for _, file := range files {
		file.events = slices.DeleteFunc(file.events, func(event tokenEvent) bool { return event.at.Before(oldest) })
		for _, event := range file.events {
			if event.at.After(now.Add(time.Minute)) {
				continue
			}
			if before, exists := merged[event.id]; exists {
				event = event.merge(before)
			}
			merged[event.id] = event
		}
	}
	l.days = make(map[string]tokenTotals)
	for _, event := range merged {
		date := event.at.In(hanoiTime).Format(time.DateOnly)
		totals := l.days[date]
		totals.tokens += event.tokens
		totals.requests++
		l.days[date] = totals
		if event.at.After(now.Add(-tokenHistory)) {
			l.recent = append(l.recent, tokenEvent{at: event.at, tokens: event.tokens})
		}
	}
	slices.SortFunc(l.recent, func(a, b tokenEvent) int { return a.at.Compare(b.at) })
}

// merge joins two records of one answer. Claude writes several while it streams.
func (e tokenEvent) merge(other tokenEvent) tokenEvent {
	if other.at.Before(e.at) {
		e.at = other.at
	}
	if e.counts == (claudeTokenCounts{}) {
		e.tokens = max(e.tokens, other.tokens)
		return e
	}
	e.counts.Input = max(e.counts.Input, other.counts.Input)
	e.counts.Output = max(e.counts.Output, other.counts.Output)
	e.counts.Write = max(e.counts.Write, other.counts.Write)
	e.counts.Read = max(e.counts.Read, other.counts.Read)
	e.tokens = e.counts.total()
	return e
}

func (f *tokenFile) record(event tokenEvent) {
	if last := len(f.events) - 1; last >= 0 && f.events[last].id == event.id {
		f.events[last] = event.merge(f.events[last])
		return
	}
	f.events = append(f.events, event)
}

const mostTokens = 1e9 // in one answer

func (c claudeTokenCounts) valid() bool {
	for _, n := range []int64{c.Input, c.Output, c.Write, c.Read} {
		if n < 0 || n > mostTokens {
			return false
		}
	}
	return c.total() > 0
}

// parseClaudeTokens reads only the usage of an answer, never its text.
func parseClaudeTokens(file *tokenFile, line []byte) {
	if !bytes.Contains(line, []byte(`"usage"`)) || !bytes.Contains(line, []byte(`"assistant"`)) {
		return
	}
	var entry struct {
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		AuditedAt time.Time `json:"_audit_timestamp"`
		Message   struct {
			ID    string             `json:"id"`
			Usage *claudeTokenCounts `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Type != "assistant" || entry.Message.ID == "" || entry.Message.Usage == nil || !entry.Message.Usage.valid() {
		return
	}
	at := entry.Timestamp
	if at.IsZero() {
		at = entry.AuditedAt
	}
	if at.IsZero() {
		return
	}
	file.record(tokenEvent{id: entry.Message.ID, at: at, counts: *entry.Message.Usage, tokens: entry.Message.Usage.total()})
}

// codexSession is the state that spans the lines of one Codex session.
type codexSession struct {
	total  int64     // the running total of the session
	replay time.Time // while a forked session repeats its parent
}

// parseCodexTokens counts the answers of a Codex session. Codex repeats its
// counters, so an unchanged total is not another answer.
func parseCodexTokens(file *tokenFile, line []byte) {
	if !bytes.Contains(line, []byte(`"token_count"`)) && !bytes.Contains(line, []byte(`"session_meta"`)) {
		return
	}
	type counts struct {
		Total *int64 `json:"total_tokens"`
	}
	var entry struct {
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		Payload   struct {
			Type   string `json:"type"`
			Forked string `json:"forked_from_id"`
			Info   *struct {
				Total counts `json:"total_token_usage"`
				Last  counts `json:"last_token_usage"`
			} `json:"info"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Timestamp.IsZero() {
		return
	}
	session := &file.codex
	if entry.Type == "session_meta" {
		if entry.Payload.Forked != "" && session.total == 0 {
			session.replay = entry.Timestamp
		}
		return
	}
	info := entry.Payload.Info
	if entry.Type != "event_msg" || entry.Payload.Type != "token_count" || info == nil || info.Total.Total == nil {
		return
	}
	total, before := *info.Total.Total, session.total
	if total == before || total < 0 {
		return
	}
	session.total = total
	// A fork starts with the counters of its parent, all written at once.
	if !session.replay.IsZero() {
		if entry.Timestamp.Sub(session.replay) <= time.Second {
			if entry.Timestamp.After(session.replay) {
				session.replay = entry.Timestamp
			}
			return
		}
		session.replay = time.Time{}
	}
	tokens := total - before
	if last := info.Last.Total; last != nil {
		tokens = *last
	} else if tokens < 0 {
		tokens = total
	}
	if tokens <= 0 || tokens > mostTokens {
		return
	}
	id := strings.Join([]string{entry.Timestamp.UTC().Format(time.RFC3339Nano), jsonNumber(total), jsonNumber(tokens)}, " ")
	file.record(tokenEvent{id: id, at: entry.Timestamp, tokens: tokens})
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
