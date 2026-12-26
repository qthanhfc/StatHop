package overview

import (
	"errors"
	"unicode/utf8"
)

type DashboardLayout struct {
	Widgets []LayoutWidget `json:"widgets"`
	VPS     string         `json:"vps,omitempty"`
	// Slot is what the place of the VPS card shows. By default it shows market
	// prices while no VPS has data. "vps" and "market" fix the choice.
	Slot      string   `json:"slot,omitempty"`
	Minutes   int      `json:"minutes,omitempty"`
	HideAI    []string `json:"hideAI,omitempty"`
	HideStats []string `json:"hideStats,omitempty"`
	HideExtra []string `json:"hideExtra,omitempty"`
}

type LayoutWidget struct {
	Kind   string `json:"kind"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	Hidden bool   `json:"hidden,omitempty"`
}

type DashboardLayoutVersion struct {
	Revision int64           `json:"revision"`
	Draft    DashboardLayout `json:"draft"`
	Received bool            `json:"received,omitempty"`
}

func DefaultDashboardLayout() DashboardLayout {
	return DashboardLayout{Widgets: []LayoutWidget{
		{Kind: "clock", X: 0, Y: 0, W: 3, H: 2},
		{Kind: "weather", X: 0, Y: 2, W: 3, H: 1},
		{Kind: "pomodoro", X: 0, Y: 3, W: 3, H: 1},
		{Kind: "ai", X: 3, Y: 0, W: 4, H: 4},
		{Kind: "computer", X: 7, Y: 0, W: 5, H: 2},
		{Kind: "vps", X: 7, Y: 2, W: 5, H: 2},
	}}
}

func (layout DashboardLayout) Validate() error {
	defaults := DefaultDashboardLayout().Widgets
	if len(layout.Widgets) != len(defaults) || !utf8.ValidString(layout.VPS) || len(layout.VPS) > 96 ||
		layout.Slot != "" && layout.Slot != "vps" && layout.Slot != "market" ||
		layout.Minutes != 0 && (layout.Minutes < 1 || layout.Minutes > 120) ||
		!layoutSet(layout.HideAI, "claude", "codex", "antigravity") ||
		!layoutSet(layout.HideStats, "short", "week", "today", "session", "tokens", "requests") ||
		!layoutSet(layout.HideExtra, "calendar", "ci", "ai") {
		return errors.New("invalid dashboard layout")
	}
	var occupied [4][12]bool
	visible := false
	for i, item := range layout.Widgets {
		minimum := defaults[i]
		if item.Kind != minimum.Kind || item.W < minimum.W || item.H < minimum.H || item.W > 12 || item.H > 4 ||
			item.X < 0 || item.Y < 0 || item.X > 12-item.W || item.Y > 4-item.H {
			return errors.New("invalid dashboard widget size or position")
		}
		if item.Hidden {
			continue
		}
		visible = true
		for row := item.Y; row < item.Y+item.H; row++ {
			for col := item.X; col < item.X+item.W; col++ {
				if occupied[row][col] {
					return errors.New("dashboard widgets overlap")
				}
				occupied[row][col] = true
			}
		}
	}
	if !visible {
		return errors.New("dashboard must show at least one widget")
	}
	return nil
}

func layoutSet(values []string, allowed ...string) bool {
	seen := make(map[string]bool, len(allowed))
	for _, value := range allowed {
		seen[value] = false
	}
	for _, value := range values {
		if used, ok := seen[value]; !ok || used {
			return false
		}
		seen[value] = true
	}
	return true
}
