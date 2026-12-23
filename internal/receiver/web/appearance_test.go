package uiassets

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var colorRule = regexp.MustCompile(`--c-([a-z-]+): ?(#[0-9a-f]{6,8}|dark|light);`)

func rules(sheet string) map[string]string {
	found := map[string]string{}
	for _, rule := range colorRule.FindAllStringSubmatch(sheet, -1) {
		found[rule[1]] = rule[2]
	}
	return found
}

func TestEveryPhoneColorIsDefinedOnce(t *testing.T) {
	studio, err := os.ReadFile("studio.css")
	if err != nil {
		t.Fatal(err)
	}
	colors := rules(string(studio))
	for _, name := range []string{"phone.css", "dashboard.css", "studio.css", "composer.css", "workspace.css", "screen.css"} {
		sheet, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, use := range regexp.MustCompile(`var\(--c-([a-z-]+)`).FindAllStringSubmatch(string(sheet), -1) {
			if colors[use[1]] == "" {
				t.Errorf("%s uses the unknown color %s", name, use[1])
			}
		}
	}
	for _, name := range []string{"theme-light.css", "theme-oled.css"} {
		for color := range rules(themeColors(name)) {
			if colors[color] == "" {
				t.Errorf("%s changes the unknown color %s", name, color)
			}
		}
	}
	for _, tint := range accentTints {
		if colors[tint.name] == "" {
			t.Errorf("unknown accent tint %s", tint.name)
		}
	}
	if accents["sky"][0] != strings.TrimPrefix(colors["accent"], "#") || accents["sky"][1] != strings.TrimPrefix(rules(themeColors("theme-light.css"))["accent"], "#") {
		t.Error("the default accent differs from the style sheets")
	}
}

func luminance(hexColor string) float64 {
	value, _ := strconv.ParseUint(hexColor[1:7], 16, 32)
	var sum float64
	for i, weight := range []float64{.2126, .7152, .0722} {
		c := float64(value>>(16-8*i)&255) / 255
		if c <= .04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+.055)/1.055, 2.4)
		}
		sum += c * weight
	}
	return sum
}

func TestTextStaysReadableOnEveryBackground(t *testing.T) {
	studio, _ := os.ReadFile("studio.css")
	for _, background := range []string{"dark", "oled", "system"} {
		for accent := range accents {
			colors := rules(string(studio))
			sheet := Appearance{Background: background, Accent: accent, NumberFont: "mono", Density: "normal", Radius: 18}.CSS()
			if !strings.Contains(sheet, "--widget-radius:18") {
				t.Fatal("the test appearance is invalid")
			}
			for name, color := range rules(sheet) { // The light rules come last and win.
				colors[name] = color
			}
			check := func(text, surface string) {
				a, b := luminance(colors[text]), luminance(colors[surface])
				if ratio := (max(a, b) + .05) / (min(a, b) + .05); ratio < 4.5 {
					t.Errorf("%s/%s: %s on %s is %.2f", background, accent, text, surface, ratio)
				}
			}
			for _, text := range []string{"ink", "muted", "detail", "accent", "green", "amber", "red", "purple", "claude", "codex", "antigravity", "orange", "soft"} {
				check(text, "card")
				check(text, "bg")
			}
			for _, text := range []string{"ink", "accent", "muted", "detail", "soft"} {
				check(text, "control")
				check(text, "sunken")
			}
			check("accent", "accent-tint")
			check("on-accent", "accent")
			check("on-ink", "ink")
			check("mint", "green-tint")
			check("rose", "red-tint")
			check("yellow", "yellow-tint")
			check("lilac", "purple-tint")
			check("sky", "blue-tint")
			check("terracotta", "orange-tint")
		}
	}
}

func TestAppearanceAcceptsOnlyKnownValues(t *testing.T) {
	a := DefaultAppearance()
	if !a.Valid() || a.CSS() != (Appearance{}).CSS() {
		t.Fatal("the default appearance is not the fallback")
	}
	first := a.Version()
	for _, change := range [][2]string{{"accent", "red;}"}, {"radius", "29"}, {"radius", "-1"}, {"radius", "1px"}, {"background", "light"}, {"other", "x"}, {"numberFont", ""}} {
		if a.Set(change[0], change[1]) || a != DefaultAppearance() {
			t.Fatalf("%v was accepted", change)
		}
	}
	for _, change := range [][2]string{{"accent", "teal"}, {"radius", "0"}, {"background", "system"}, {"numberFont", "grotesk"}, {"density", "compact"}} {
		before := a.Version()
		if !a.Set(change[0], change[1]) || a.Version() == before {
			t.Fatalf("%v was not applied", change)
		}
	}
	if a.Version() == first || !strings.Contains(a.CSS(), "--widget-radius:0;") || !strings.Contains(a.CSS(), "prefers-color-scheme: light") {
		t.Fatal(a.CSS())
	}
}
