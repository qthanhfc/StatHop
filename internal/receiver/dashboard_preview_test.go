package receiver

import (
	"regexp"
	"strings"
	"testing"

	ui "syncvoice/internal/receiver/web"
)

// The preview on the PC leaves out calendar.css, so every part of the board
// needs its style in the sheets that the preview has.
func TestPreviewHasTheStylesOfTheBoard(t *testing.T) {
	preview := DashboardPreview("test-nonce")
	styles, _, _ := strings.Cut(preview, "</style>")
	_, board, _ := strings.Cut(ui.Released(string(phonePage)), `<main class="dashboard"`)
	board, _, ok := strings.Cut(board, "</main>")
	if !ok {
		t.Fatal("the page has no board")
	}
	// These names only mark a card and take the shared style.
	seen := map[string]bool{"dash-cpu": true, "dash-drive": true}
	for _, list := range regexp.MustCompile(`class="([^"]+)"`).FindAllStringSubmatch(board, -1) {
		for _, class := range strings.Fields(list[1]) {
			if !strings.HasPrefix(class, "dash-") || seen[class] {
				continue
			}
			seen[class] = true
			if !regexp.MustCompile(`\.`+regexp.QuoteMeta(class)+`[^\w-]`).MatchString(styles) && !strings.Contains(preview, `".`+class) {
				t.Errorf("no style for %s in the preview", class)
			}
		}
	}
	if len(seen) < 40 || !seen["dash-open-calendar"] {
		t.Fatal(len(seen), "classes")
	}
}
