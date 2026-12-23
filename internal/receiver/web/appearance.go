package uiassets

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// Appearance is how StatHop looks on every phone. The PC window keeps its own look.
type Appearance struct {
	Background string `json:"background"`
	Accent     string `json:"accent"`
	NumberFont string `json:"numberFont"`
	Density    string `json:"density"`
	Radius     int    `json:"radius"`
}

const maxWidgetRadius = 28

var (
	defaultAppearance = Appearance{Background: "dark", Accent: "sky", NumberFont: "mono", Density: "normal", Radius: 18}

	numberFonts = map[string]string{
		"mono":    `"Dashboard Mono", "JetBrains Mono", monospace`,
		"inter":   `"Dashboard Inter", Inter, system-ui, sans-serif`,
		"grotesk": `"Dashboard Grotesk", "Dashboard Inter", system-ui, sans-serif`,
	}
	densities = map[string]string{"comfortable": "1.3", "normal": "1", "compact": ".65"}
	// The second color of each accent has enough contrast on a light background.
	accents = map[string][2]string{
		"sky": {"7dd3fc", "0369a1"}, "teal": {"5eead4", "0d6660"}, "violet": {"a78bfa", "6d28d9"},
		"amber": {"fbbf24", "8f5d00"}, "orange": {"fb923c", "9f4307"},
	}
	// Tints of the accent over the widget background, in percent.
	accentTints = []struct {
		name    string
		percent int
	}{
		{"sending", 5}, {"preview", 5}, {"target", 8}, {"picked", 9}, {"accent-tint", 14}, {"accent-chip", 12},
		{"accent-fill", 17}, {"accent-soft", 17}, {"accent-line", 18}, {"accent-focus", 45},
	}
)

func DefaultAppearance() Appearance { return defaultAppearance }

func (a Appearance) Valid() bool {
	_, accent := accents[a.Accent]
	_, font := numberFonts[a.NumberFont]
	_, density := densities[a.Density]
	return accent && font && density && a.Radius >= 0 && a.Radius <= maxWidgetRadius &&
		(a.Background == "dark" || a.Background == "oled" || a.Background == "system")
}

// Set changes one property and reports whether the value is known.
func (a *Appearance) Set(property, value string) bool {
	next := *a
	switch property {
	case "background":
		next.Background = value
	case "accent":
		next.Accent = value
	case "numberFont":
		next.NumberFont = value
	case "density":
		next.Density = value
	case "radius":
		radius, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		next.Radius = radius
	default:
		return false
	}
	if !next.Valid() {
		return false
	}
	*a = next
	return true
}

// CSS replaces the values at the top of studio.css. An invalid appearance keeps them.
func (a Appearance) CSS() string {
	if !a.Valid() {
		a = defaultAppearance
	}
	var sheet strings.Builder
	fmt.Fprintf(&sheet, ":root {\n--widget-radius:%d;\n--density:%s;\n--number-font:%s;\n", a.Radius, densities[a.Density], numberFonts[a.NumberFont])
	card := "12151a"
	if a.Background == "oled" {
		card = "08090b"
		sheet.WriteString(themeColors("theme-oled.css"))
	}
	sheet.WriteString(accentColors(a.Accent, 0, card) + "}\n")
	if a.Background == "system" {
		sheet.WriteString("@media (prefers-color-scheme: light) {\n:root {\n" + themeColors("theme-light.css") + accentColors(a.Accent, 1, "ffffff") + "}\n}\n")
	}
	return sheet.String()
}

// Version changes with the style sheet, so an open page knows when to load it again.
func (a Appearance) Version() string {
	sum := sha256.Sum256([]byte(a.CSS()))
	return hex.EncodeToString(sum[:6])
}

// Sheet is CSS with its version, which the page compares with later answers.
func (a Appearance) Sheet() string {
	return a.CSS() + ":root { --appearance: " + a.Version() + "; }\n"
}

func themeColors(name string) string {
	colors, _ := assets.ReadFile(name)
	return string(colors)
}

func accentColors(accent string, scheme int, card string) string {
	if accent == defaultAppearance.Accent {
		return "" // The style sheets already have tuned tints for the default color.
	}
	color := accents[accent][scheme]
	colors := fmt.Sprintf("--c-accent:#%s;\n--c-accent-wash:#%s2e;\n--c-accent-edge:#%s99;\n", color, color, color)
	for _, tint := range accentTints {
		colors += "--c-" + tint.name + ":#" + mixColors(color, card, tint.percent) + ";\n"
	}
	return colors
}

func mixColors(color, base string, percent int) string {
	a, _ := hex.DecodeString(color)
	b, _ := hex.DecodeString(base)
	for i := range a {
		a[i] = byte((int(a[i])*percent + int(b[i])*(100-percent)) / 100)
	}
	return hex.EncodeToString(a)
}
