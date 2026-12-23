// Package uiassets embeds the shared design primitives for the local Windows window.
package uiassets

import (
	"embed"
	"encoding/base64"
	"regexp"
	"strings"
)

//go:embed studio.css theme-light.css theme-oled.css dashboard-fonts/*.woff2
var assets embed.FS

//go:embed stathop-icon-64.png
var appIconPNG []byte

var plannedMarkup = regexp.MustCompile(`(?s)<!-- planned -->.*?<!-- /planned -->`)

// Released drops controls whose feature is not finished. They stay in the source
// between planned comments, so finishing a feature only removes its markers.
func Released(page string) string {
	return plannedMarkup.ReplaceAllString(page, "")
}

func AppIconPNG() []byte {
	return appIconPNG
}

func DesktopStyles() string {
	var sheet strings.Builder
	fonts, _ := assets.ReadDir("dashboard-fonts")
	for _, file := range fonts {
		name := file.Name()
		if strings.HasPrefix(name, "space-") {
			continue // Only the phone offers this number font.
		}
		family, weight := "Inter", "100 900"
		if strings.HasPrefix(name, "jetbrains-") {
			family, weight = "JetBrains Mono", "100 800"
		}
		font, _ := assets.ReadFile("dashboard-fonts/" + name)
		sheet.WriteString("@font-face{font-family:'" + family + "';font-weight:" + weight + ";src:url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(font) + ") format('woff2');")
		if strings.Contains(name, "-vi.") {
			sheet.WriteString("unicode-range:U+0102-0103,U+0110-0111,U+0128-0129,U+0168-0169,U+01A0-01A1,U+01AF-01B0,U+0300-0301,U+0303-0304,U+0308-0309,U+0323,U+0329,U+1EA0-1EF9,U+20AB;")
		}
		if strings.Contains(name, "-ext.") {
			sheet.WriteString("unicode-range:U+0100-02BA,U+1E00-1E9F;")
		}
		sheet.WriteString("}\n")
	}
	css, _ := assets.ReadFile("studio.css")
	sheet.Write(css)
	return sheet.String()
}
