package main

import (
	"bytes"
	"image"
	"image/draw"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"syncvoice/internal/receiver"
)

func TestShortcutIconsAreReadOnceAndFollowTheirShortcut(t *testing.T) {
	s := loadWindowsMediaSettings(filepath.Join(t.TempDir(), "media-apps.json"))
	var reads atomic.Int32
	failing := "docs.example"
	s.readIcon = func(app windowsMediaApp) []byte {
		reads.Add(1)
		time.Sleep(10 * time.Millisecond)
		if app.Kind == "website" && strings.Contains(app.Target, failing) {
			return nil
		}
		return []byte("icon of " + app.iconSource())
	}
	editor := windowsMediaApp{Name: "Editor", ParsingName: `C:\Editor.exe`}
	mail := windowsMediaApp{Name: "Mail", ParsingName: "stathop:01", Kind: "website", Target: "https://Mail.example/inbox"}
	calendar := windowsMediaApp{Name: "Calendar", ParsingName: "stathop:02", Kind: "website", Target: "https://mail.example/calendar"}
	undo := windowsMediaApp{Name: "Undo", ParsingName: "stathop:03", Kind: "keys", Target: "undo"}
	if err := s.save([]windowsMediaApp{editor, mail, calendar, undo}); err != nil {
		t.Fatal(err)
	}
	if apps := s.apps(); apps[0].Glyph != "" || apps[1].Glyph != "browser" || apps[3].Glyph != "undo" {
		t.Fatalf("%+v", apps)
	}
	icons, revision, missing := s.iconChanges(0)
	if len(icons) != 0 || !slices.Equal(missing, []string{editor.id(), mail.id(), calendar.id()}) {
		t.Fatal(icons, missing)
	}
	var phones sync.WaitGroup
	for range 8 {
		for _, app := range s.selected {
			phones.Go(func() {
				want := "icon of " + app.iconSource()
				if app.Kind == "keys" {
					want = ""
				}
				if got := string(s.icon(app.id())); got != want {
					t.Errorf("%s = %q", app.Name, got)
				}
			})
		}
	}
	phones.Wait()
	if reads.Load() != 2 { // The two pages share one site.
		t.Fatal(reads.Load(), "lookups")
	}
	icons, revision, missing = s.iconChanges(revision)
	if len(icons) != 3 || len(missing) != 0 {
		t.Fatal(slices.Collect(maps.Keys(icons)), missing)
	}
	if again, same, _ := s.iconChanges(revision); again != nil || same != revision {
		t.Fatal("unchanged icons were sent again")
	}
	// A new name or color keeps the icon. Another address needs another one.
	mail.Name, mail.Color = "Post", "blue"
	calendar.Target = "https://docs.example/"
	if err := s.save([]windowsMediaApp{mail, calendar}); err != nil {
		t.Fatal(err)
	}
	icons, revision, missing = s.iconChanges(revision)
	if len(icons) != 1 || icons[mail.id()] == "" || !slices.Equal(missing, []string{calendar.id()}) || len(s.icons) != 1 {
		t.Fatal(icons, missing)
	}
	// A site without an icon is not asked again right away.
	for range 3 {
		if s.icon(calendar.id()) != nil {
			t.Fatal("unexpected icon")
		}
	}
	if _, _, missing = s.iconChanges(revision); reads.Load() != 3 || len(missing) != 0 {
		t.Fatal(reads.Load(), missing)
	}
	failing = "nothing"
	source := calendar.iconSource()
	s.icons[source] = shortcutIcon{retry: time.Now().Add(-time.Second)}
	if _, _, missing = s.iconChanges(revision); len(missing) != 1 || !bytes.Contains(s.icon(calendar.id()), []byte("docs.example")) {
		t.Fatal("the lookup was not repeated later")
	}
	if s.icon(editor.id()) != nil {
		t.Fatal("a removed shortcut still has an icon")
	}
}

func TestSmallWindowsIconsFillTheirTile(t *testing.T) {
	for _, tc := range []struct{ used, want image.Rectangle }{
		{image.Rect(0, 0, 32, 32), image.Rect(0, 0, 32, 32)},     // Top left corner.
		{image.Rect(24, 30, 72, 66), image.Rect(24, 24, 72, 72)}, // Centered and wide.
		{image.Rect(80, 0, 96, 40), image.Rect(56, 0, 96, 40)},   // Stays inside the picture.
		{image.Rect(8, 8, 88, 88), image.Rect(0, 0, 96, 96)},     // A normal margin.
		{image.Rectangle{}, image.Rect(0, 0, 96, 96)},
	} {
		icon := image.NewRGBA(image.Rect(0, 0, 96, 96))
		draw.Draw(icon, tc.used, image.White, image.Point{}, draw.Src)
		if got := trimIcon(icon).Bounds(); got != tc.want {
			t.Errorf("%v became %v, want %v", tc.used, got, tc.want)
		}
	}
}

func TestShortcutPicturesExistOnThePhoneAndThePC(t *testing.T) {
	glyphs := receiver.ShortcutGlyphs()
	page := studioPage("test-nonce", false)
	for name := range shortcutKeys {
		if !strings.Contains(glyphs, `id="media-icon-`+name+`"`) {
			t.Error("missing picture for", name)
		}
	}
	if !strings.Contains(glyphs, `id="media-icon-browser"`) || strings.Count(page, `<template id="media-icon-undo">`) != 1 {
		t.Error("the PC page does not have the shared pictures")
	}
}
