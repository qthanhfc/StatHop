package receiver

import (
	"encoding/base64"
	"regexp"
	"strings"

	ui "syncvoice/internal/receiver/web"
)

// Letters outside Vietnamese and Latin-1 fall back to a system font in the
// preview. The font for them would add 150 KB to the Windows page.
var previewSkippedFont = regexp.MustCompile(`@font-face \{[^}]*inter-latin-ext[^}]*\}\r?\n`)

var glyphTemplates = regexp.MustCompile(`<template id="media-icon-[^>]*>.*?</template>`)

// ShortcutGlyphs shares the pictures of web pages and key shortcuts with the PC window.
func ShortcutGlyphs() string {
	return strings.Join(glyphTemplates.FindAllString(string(phonePage), -1), "\n")
}

var previewResources = regexp.MustCompile(`(?s)<script\b[^>]*>.*?</script>|<link\b[^>]*>`)

// DashboardPreview is the phone document rendered without session, network or
// device input scripts. The desktop hosts it in an opaque sandboxed iframe.
func DashboardPreview(nonce string) string {
	doc := previewResources.ReplaceAllString(ui.Released(string(phonePage)), "")
	read := func(name string) string {
		content, _ := dashboardAssets.ReadFile("web/" + name)
		return string(content)
	}
	dataURL := func(mimeType, content string) string {
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString([]byte(content))
	}
	styles := string(phoneStyle) + previewSkippedFont.ReplaceAllString(read("dashboard.css"), "") + read("studio.css") + read("composer.css") + read("workspace.css") + read("market.css")
	fonts, _ := dashboardAssets.ReadDir("web/dashboard-fonts")
	for _, font := range fonts {
		name := "dashboard-fonts/" + font.Name()
		if strings.HasSuffix(name, ".woff2") {
			styles = strings.ReplaceAll(styles, "/"+name, dataURL("font/woff2", read(name)))
		}
	}
	for _, provider := range []string{"claude", "codex", "antigravity"} {
		name := "dashboard-logos/" + provider + ".png"
		doc = strings.ReplaceAll(doc, "/"+name, dataURL("image/png", string(DashboardProviderIcon(provider))))
	}
	doc = strings.ReplaceAll(doc, ` src="/screen-awake.mp4"`, "")
	doc = strings.ReplaceAll(doc, ` src="/pomodoro-bell.wav"`, "")
	head := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; font-src data:; style-src 'unsafe-inline'; script-src 'nonce-` + nonce + `'">` +
		"<style>" + styles + "</style>"
	doc = strings.Replace(doc, "</head>", head+"</head>", 1)
	scripts := read("dashboard.js") + "\n" + read("market.js") + "\n" + read("layout-preview.js")
	return strings.Replace(doc, "</body>", `<script nonce="`+nonce+`">`+scripts+"</script></body>", 1)
}
