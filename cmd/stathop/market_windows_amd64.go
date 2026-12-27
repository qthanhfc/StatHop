package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"stathop/internal/market"
	"stathop/internal/userdata"
)

type studioMarketSearch struct {
	Request uint64
	Busy    bool
	Problem string `json:",omitempty"`
	Found   []market.Listing
}

type studioMarket struct {
	On, RedUp bool
	View      market.View
	Search    studioMarketSearch
	Problem   string `json:",omitempty"`
}

func marketSettingsPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "market.json")
	}
	return ""
}

func readMarketSettings(file string) market.Settings {
	settings := market.Settings{}
	if data, err := os.ReadFile(file); err == nil && len(data) <= 16<<10 && json.Unmarshal(data, &settings) == nil && settings.Symbols != nil {
		return settings
	}
	return market.DefaultSettings()
}

// setupMarket comes before the first listener, which offers the prices to phones.
func (d *desktop) setupMarket() {
	path := marketSettingsPath()
	d.dashboard.overview.market = market.New(readMarketSettings(path), market.Source, func(next market.Settings) error {
		return writeOverviewJSON(path, next)
	})
}

// marketView reads prices only for a page that somebody can see.
func (d *desktop) marketView(top int) (view market.View) {
	if service := d.dashboard.overview.market; service.Enabled() && d.window != nil && d.window.Visible() {
		view, _ = service.Look(top)
	}
	return view
}

func marketProblem(err error) string {
	for code, known := range map[string]error{"unknown": market.ErrUnknown, "full": market.ErrFull, "unsaved": market.ErrNotKept, "source": market.ErrNotRead} {
		if errors.Is(err, known) {
			return code
		}
	}
	return "invalid"
}

func (s *studioView) marketState() *studioMarket {
	service := s.owner.dashboard.overview.market
	if service == nil {
		return nil
	}
	settings := service.Settings()
	return &studioMarket{On: !settings.Off, RedUp: settings.RedUp, View: s.owner.marketView(0), Search: s.marketSearch, Problem: s.marketNotice}
}

func (s *studioView) marketAction(r studioAction) {
	d := s.owner
	o := &d.dashboard.overview
	service := o.market
	if service == nil || o.ctx == nil || o.ctx.Err() != nil {
		return
	}
	s.marketNotice = ""
	report := func(err error) {
		if err != nil {
			s.marketNotice = marketProblem(err)
			d.logger().Warn("market not changed", "action", r.Action, "error", err)
		}
	}
	switch r.Action {
	case "market-switch":
		report(service.Switch(r.Value == "on"))
	case "market-colors":
		report(service.Color(r.Value == "red"))
	case "market-top", "market-up", "market-down", "market-remove":
		change := market.Change{ID: r.Key, Action: strings.TrimPrefix(r.Action, "market-")}
		if step := map[string]int{"up": -1, "down": 1}[change.Action]; step != 0 {
			change.Action, change.Step = "move", step
		}
		report(service.Edit(o.ctx, change))
		s.markFound()
	case "market-add":
		// The list of coins may have to be read again first.
		go func(ctx context.Context) {
			err := service.Edit(ctx, market.Change{Action: "add", ID: r.Key})
			d.onUI(func() {
				report(err)
				s.markFound()
				s.refresh()
			})
		}(o.ctx)
	case "market-search":
		if utf8.RuneCountInString(r.Value) > 30 {
			return
		}
		s.marketSearch = studioMarketSearch{Request: r.ID, Busy: true, Found: s.marketSearch.Found}
		go func(ctx context.Context) {
			found, err := service.Search(ctx, r.Value)
			d.onUI(func() {
				if s.marketSearch.Request != r.ID {
					return
				}
				s.marketSearch = studioMarketSearch{Request: r.ID, Found: found}
				if err != nil {
					s.marketSearch.Problem = marketProblem(err)
				}
				s.refresh()
			})
		}(o.ctx)
	}
}

// markFound updates the marks in the open search results.
func (s *studioView) markFound() {
	watched := make(map[string]bool)
	for _, id := range s.owner.dashboard.overview.market.Settings().Symbols {
		watched[id] = true
	}
	found := append([]market.Listing(nil), s.marketSearch.Found...)
	for i := range found {
		found[i].Added = watched[found[i].ID]
	}
	s.marketSearch.Found = found
}
