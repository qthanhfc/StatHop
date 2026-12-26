package running

import (
	"slices"
	"strconv"
)

// Wait is the state of a shutdown that comes after the scripts.
type Wait struct {
	Count   int      `json:"count"`
	Scripts []Script `json:"scripts,omitempty"` // the first ones
}

// Waiting returns what a phone or the window shows for the scripts that are left.
func Waiting(left []Script) *Wait {
	return &Wait{Count: len(left), Scripts: slices.Clone(left[:min(3, len(left))])}
}

// Finish tells when the scripts have ended. A person can leave some of them
// out, such as a server that never ends by itself. Scripts that start later
// count too, because one command often starts after another.
type Finish struct {
	ids   map[string]bool
	names map[Script]bool
}

// WaitFor waits for every script of the report except those with the given IDs.
func WaitFor(report Report, except []string) *Finish {
	f := &Finish{ids: make(map[string]bool), names: make(map[Script]bool)}
	for _, id := range except {
		f.ids[id] = true
	}
	for _, s := range report.whole() {
		if f.ids[s.ID] && s.Name != "" {
			f.names[Script{Name: s.Name, Kind: s.Kind}] = true
		}
	}
	return f
}

// Left returns the scripts that the shutdown still waits for.
func (f *Finish) Left(report Report) []Script {
	left := []Script{}
	for _, s := range report.whole() {
		// A server that restarts has a new ID and the same name.
		if !f.ids[s.ID] && !f.names[Script{Name: s.Name, Kind: s.Kind}] {
			left = append(left, s)
		}
	}
	return left
}

// key tells one run of a program from another with the same number.
func (p process) key() string {
	started := int64(0)
	if !p.started.IsZero() {
		started = p.started.UnixNano()
	}
	return strconv.FormatUint(uint64(p.id), 16) + "-" + strconv.FormatInt(started, 16)
}

// Unnamed keeps only the count, for a window that is locked.
func (w *Wait) Unnamed() *Wait {
	if w == nil {
		return nil
	}
	return &Wait{Count: w.Count}
}
