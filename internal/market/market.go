// Package market reads coin prices for the phone board. The PC asks Binance's
// public market data service directly. It needs no account and no key, and it
// gets only the symbols that are watched. Nothing is read while nobody looks.
package market

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// Source is the market data host without trading or account functions.
	Source     = "https://data-api.binance.vision"
	MaxSymbols = 5
	quote      = "USDT"

	pollEvery   = 3 * time.Second
	lookFor     = 12 * time.Second // a phone asks every few seconds while it shows prices
	lineEvery   = 5 * time.Minute
	linesAtOnce = 8
	catalogFor  = time.Hour
	linePoints  = 48
)

var (
	ErrOff     = errors.New("market prices are switched off")
	ErrInvalid = errors.New("invalid market request")
	ErrUnknown = errors.New("unknown symbol")
	ErrFull    = errors.New("too many symbols")
	ErrNotRead = errors.New("the price source did not answer")
	ErrNotKept = errors.New("the symbols were not saved")
)

// Settings is kept on the PC.
type Settings struct {
	Off     bool     `json:"off,omitempty"`
	RedUp   bool     `json:"redUp,omitempty"` // red for a rise, as in China and Japan
	Symbols []string `json:"symbols"`
}

func DefaultSettings() Settings {
	return Settings{Symbols: []string{"BTCUSDT", "ETHUSDT", "BNBUSDT", "SOLUSDT"}}
}

func (s Settings) Valid() bool {
	seen := make(map[string]bool)
	for _, id := range s.Symbols {
		if !validSymbol(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return len(s.Symbols) <= MaxSymbols
}

// Fit keeps the coins that this version can follow. A list from another version
// can be longer or have other symbols.
func (s Settings) Fit() Settings {
	kept := []string{}
	for _, id := range s.Symbols {
		if len(kept) < MaxSymbols && validSymbol(id) && !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	s.Symbols = kept
	return s
}

func validSymbol(id string) bool {
	return len(id) > len(quote) && len(id) <= 24 && strings.HasSuffix(id, quote) &&
		strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") == ""
}

// Item is one symbol as a phone shows it.
type Item struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
	// The values of the last 24 hours. Without a price the symbol was not read
	// yet, or Gone says that the source no longer trades it.
	Price  float64   `json:"price,omitempty"`
	Open   float64   `json:"open,omitempty"`
	High   float64   `json:"high,omitempty"`
	Low    float64   `json:"low,omitempty"`
	Volume float64   `json:"volume,omitempty"` // in USDT
	Gone   bool      `json:"gone,omitempty"`
	Line   []float64 `json:"line,omitempty"`
}

// View is what a phone or the window on the PC shows.
type View struct {
	Items []Item `json:"items"`
	Count int    `json:"count"`
	Max   int    `json:"max"`
	RedUp bool   `json:"redUp,omitempty"`
	// AgeMS is the time since the last good reading. The clock of the PC or the
	// phone may be wrong, so no time of day is sent.
	AgeMS *int64 `json:"ageMs,omitempty"`
	// Problem names why the last reading failed: offline, refused, busy or failed.
	Problem string `json:"problem,omitempty"`
}

// Listing is a symbol that can be added.
type Listing struct {
	ID    string  `json:"id"`
	Code  string  `json:"code"`
	Name  string  `json:"name,omitempty"`
	Price float64 `json:"price"`
	Added bool    `json:"added,omitempty"`
}

// Change edits the list. Step moves a symbol: -1 is one place up.
type Change struct {
	Action string `json:"action"` // add, remove, top or move
	ID     string `json:"id"`
	Step   int    `json:"step,omitempty"`
}

type line struct {
	closes []float64
	at     time.Time // of the last attempt
}

type Service struct {
	source source
	save   func(Settings) error
	wake   chan struct{}
	now    func() time.Time
	every  time.Duration

	mu       sync.Mutex
	settings Settings
	quotes   map[string]ticker
	gone     map[string]bool
	lines    map[string]line
	charts   map[chartKey]chart
	catalog  []ticker // by turnover
	listedAt time.Time
	readAt   time.Time
	looked   time.Time
	problem  string
	notify   func()
}

// New returns a service that reads nothing until Run is called and somebody
// looks. save keeps changed settings.
func New(settings Settings, address string, save func(Settings) error) *Service {
	fit := settings.Fit()
	if len(fit.Symbols) == 0 && len(settings.Symbols) > 0 {
		fit = DefaultSettings()
	}
	settings = fit
	return &Service{source: newSource(address), save: save, settings: settings, wake: make(chan struct{}, 1), now: time.Now, every: pollEvery,
		quotes: make(map[string]ticker), gone: make(map[string]bool), lines: make(map[string]line), charts: make(map[chartKey]chart)}
}

// OnChange sets a function that runs after every reading and every edit.
func (s *Service) OnChange(notify func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notify = notify
}

func (s *Service) changed() {
	s.mu.Lock()
	notify := s.notify
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
}

func (s *Service) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.settings
	kept.Symbols = slices.Clone(kept.Symbols)
	return kept
}

func (s *Service) Enabled() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.settings.Off
}

// Run reads prices while somebody looks, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if !s.watched() {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			}
		}
		pause := max(s.every, s.read(ctx))
		s.changed()
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

func (s *Service) watched() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.settings.Off && len(s.settings.Symbols) > 0 && !s.looked.IsZero() && s.now().Sub(s.looked) < lookFor
}

func (s *Service) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Look returns the first top symbols, or all of them for zero, and keeps the
// prices coming for a while.
func (s *Service) Look(top int) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings.Off {
		return View{}, ErrOff
	}
	now := s.now()
	s.looked = now
	s.nudge()
	symbols := s.settings.Symbols
	view := View{Items: []Item{}, Count: len(symbols), Max: MaxSymbols, RedUp: s.settings.RedUp, Problem: s.problem}
	if !s.readAt.IsZero() {
		age := max(0, now.Sub(s.readAt).Milliseconds())
		view.AgeMS = &age
	}
	if top > 0 && top < len(symbols) {
		symbols = symbols[:top]
	}
	for _, id := range symbols {
		code := strings.TrimSuffix(id, quote)
		item := Item{ID: id, Code: code, Name: names[code], Gone: s.gone[id], Line: s.lines[id].closes}
		if q, ok := s.quotes[id]; ok && !item.Gone {
			item.Price, item.Open, item.High, item.Low, item.Volume = float64(q.Last), float64(q.Open), float64(q.High), float64(q.Low), float64(q.Turnover)
		}
		view.Items = append(view.Items, item)
	}
	return view, nil
}

// read does one round. It returns how long the source wants to be left alone.
func (s *Service) read(ctx context.Context) time.Duration {
	s.mu.Lock()
	var wanted []string
	for _, id := range s.settings.Symbols {
		if !s.gone[id] {
			wanted = append(wanted, id)
		}
	}
	s.mu.Unlock()
	if len(wanted) == 0 {
		return 0
	}
	found, err := s.source.tickers(ctx, wanted)
	if errors.Is(err, errBadSymbol) {
		// One symbol that is no longer traded fails the whole request.
		if err = s.list(ctx, true); err == nil {
			s.mu.Lock()
			for _, id := range wanted {
				s.gone[id] = !s.listed(id)
			}
			s.mu.Unlock()
		}
		return 0
	}
	if ctx.Err() != nil {
		return 0
	}
	s.mu.Lock()
	s.problem = problemOf(err)
	if err == nil {
		s.readAt = s.now()
		for _, t := range found {
			s.quotes[t.Symbol] = t
		}
	}
	s.mu.Unlock()
	if err != nil {
		return pauseOf(err)
	}
	return s.readLines(ctx, wanted)
}

// readLines refreshes the small charts, a few at a time.
func (s *Service) readLines(ctx context.Context, wanted []string) time.Duration {
	left := linesAtOnce
	for _, id := range wanted {
		s.mu.Lock()
		old := s.lines[id]
		due := old.at.IsZero() || s.now().Sub(old.at) >= lineEvery
		s.mu.Unlock()
		if !due {
			continue
		}
		if left--; left < 0 {
			break
		}
		points, err := s.source.candles(ctx, id, "30m", linePoints)
		if ctx.Err() != nil {
			return 0
		}
		next := line{closes: old.closes, at: s.now()}
		if err == nil {
			next.closes = nil
			for _, p := range points {
				next.closes = append(next.closes, p[1])
			}
		} else if wait := pauseOf(err); wait > 0 {
			return wait
		}
		s.mu.Lock()
		s.lines[id] = next
		s.mu.Unlock()
	}
	return 0
}

// listed reports whether the last catalog has the symbol. The caller holds mu.
func (s *Service) listed(id string) bool {
	return slices.ContainsFunc(s.catalog, func(t ticker) bool { return t.Symbol == id })
}

// list reads every coin that is traded now, the busiest first.
func (s *Service) list(ctx context.Context, fresh bool) error {
	s.mu.Lock()
	known := len(s.catalog) > 0 && !fresh && s.now().Sub(s.listedAt) < catalogFor
	s.mu.Unlock()
	if known {
		return nil
	}
	// This is the largest answer. It is finished and kept even when the phone
	// gives up, so that the next try has it.
	all, err := s.source.tickers(context.WithoutCancel(ctx), nil)
	if err != nil {
		return errors.Join(ErrNotRead, err)
	}
	var newest int64
	for _, t := range all {
		newest = max(newest, t.Closed)
	}
	all = slices.DeleteFunc(all, func(t ticker) bool {
		return !validSymbol(t.Symbol) || t.Trades == 0 || t.Last <= 0 || newest-t.Closed > time.Hour.Milliseconds()
	})
	slices.SortStableFunc(all, func(a, b ticker) int {
		switch {
		case a.Turnover > b.Turnover:
			return -1
		case a.Turnover < b.Turnover:
			return 1
		}
		return 0
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalog, s.listedAt = all, s.now()
	return nil
}

// Search finds coins by symbol or name. An empty text returns the busiest.
func (s *Service) Search(ctx context.Context, text string) ([]Listing, error) {
	text = strings.ToUpper(strings.TrimSpace(text))
	if len(text) > 40 {
		return nil, ErrInvalid
	}
	if !s.Enabled() {
		return nil, ErrOff
	}
	if err := s.list(ctx, false); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ranks := [4][]Listing{}
	for _, t := range s.catalog {
		code := strings.TrimSuffix(t.Symbol, quote)
		name := strings.ToUpper(names[code])
		rank := 0
		switch {
		case code == text || text == "":
		case strings.HasPrefix(code, text):
			rank = 1
		case strings.HasPrefix(name, text):
			rank = 2
		case strings.Contains(code, text) || strings.Contains(name, text):
			rank = 3
		default:
			continue
		}
		ranks[rank] = append(ranks[rank], Listing{ID: t.Symbol, Code: code, Name: names[code], Price: float64(t.Last),
			Added: slices.Contains(s.settings.Symbols, t.Symbol)})
	}
	found := slices.Concat(ranks[:]...)
	return append([]Listing{}, found[:min(len(found), 20)]...), nil
}

// Edit changes the list of symbols.
func (s *Service) Edit(ctx context.Context, change Change) error {
	if !validSymbol(change.ID) {
		return ErrInvalid
	}
	if !s.Enabled() {
		return ErrOff
	}
	if change.Action == "add" {
		if err := s.list(ctx, false); err != nil {
			return err
		}
	}
	return s.edit(func(next *Settings) error {
		at := slices.Index(next.Symbols, change.ID)
		if change.Action == "add" {
			known := slices.IndexFunc(s.catalog, func(t ticker) bool { return t.Symbol == change.ID })
			switch {
			case at >= 0:
				return nil
			case known < 0:
				return ErrUnknown
			case len(next.Symbols) >= MaxSymbols:
				return ErrFull
			}
			// The price from the search shows until the next reading.
			delete(s.gone, change.ID)
			s.quotes[change.ID] = s.catalog[known]
			next.Symbols = append(next.Symbols, change.ID)
			return nil
		}
		if at < 0 {
			return ErrUnknown
		}
		to := at
		switch {
		case change.Action == "remove":
			next.Symbols = slices.Delete(next.Symbols, at, at+1)
			return nil
		case change.Action == "top":
			to = 0
		case change.Action == "move" && (change.Step == 1 || change.Step == -1):
			to = max(0, min(len(next.Symbols)-1, at+change.Step))
		default:
			return ErrInvalid
		}
		next.Symbols = slices.Insert(slices.Delete(next.Symbols, at, at+1), to, change.ID)
		return nil
	})
}

// Switch turns all prices on or off.
func (s *Service) Switch(on bool) error {
	return s.edit(func(next *Settings) error {
		next.Off = !on
		return nil
	})
}

// Color chooses red or green for a rise.
func (s *Service) Color(redUp bool) error {
	return s.edit(func(next *Settings) error {
		next.RedUp = redUp
		return nil
	})
}

// Replace takes settings from a file.
func (s *Service) Replace(settings Settings) error {
	if !settings.Valid() {
		return ErrInvalid
	}
	return s.edit(func(next *Settings) error {
		*next = settings
		return nil
	})
}

func (s *Service) edit(apply func(*Settings) error) error {
	s.mu.Lock()
	next := s.settings
	next.Symbols = append([]string{}, next.Symbols...)
	err := apply(&next)
	if err == nil && (next.Off != s.settings.Off || next.RedUp != s.settings.RedUp || !slices.Equal(next.Symbols, s.settings.Symbols)) {
		if saved := s.save(next); saved != nil {
			err = errors.Join(ErrNotKept, saved)
		} else {
			s.settings = next
			s.forget()
		}
	}
	s.mu.Unlock()
	if err == nil {
		s.nudge()
		s.changed()
	}
	return err
}

// forget drops what belongs to symbols that are no longer watched.
func (s *Service) forget() {
	keep := func(id string) bool { return slices.Contains(s.settings.Symbols, id) }
	for id := range s.quotes {
		if !keep(id) {
			delete(s.quotes, id)
		}
	}
	for id := range s.lines {
		if !keep(id) {
			delete(s.lines, id)
		}
	}
	for id := range s.gone {
		if !keep(id) {
			delete(s.gone, id)
		}
	}
}
