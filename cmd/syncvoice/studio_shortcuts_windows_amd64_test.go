package main

import (
	"path/filepath"
	"testing"
)

func TestShortcutEditPreservesOrderAndAppIdentity(t *testing.T) {
	settings := loadWindowsMediaSettings(filepath.Join(t.TempDir(), "apps.json"))
	app := windowsMediaApp{Name: "Editor", ParsingName: `C:\Program Files\Editor\app.exe`}
	if err := settings.save([]windowsMediaApp{app}); err != nil {
		t.Fatal(err)
	}
	d := &desktop{mediaApps: settings}
	s := &studioView{owner: d, page: "remote"}
	create := shortcutEdit{Name: "Website", Kind: "website", Target: "https://example.org/", Color: "teal", Confirm: true}
	s.shortcutAction(studioAction{Action: "shortcut-save", Shortcut: &create})
	if len(settings.selected) != 2 || settings.selected[0].id() != app.id() {
		t.Fatalf("app changed: %+v", settings.selected)
	}
	newID := settings.selected[1].id()
	s.shortcutAction(studioAction{Action: "shortcut-move", Key: newID, Value: "up"})
	create.ID, create.Name = newID, "Updated"
	s.shortcutAction(studioAction{Action: "shortcut-save", Key: newID, Shortcut: &create})
	reloaded := loadWindowsMediaSettings(settings.path)
	if len(reloaded.selected) != 2 || reloaded.selected[0].id() != newID || reloaded.selected[0].Name != "Updated" || reloaded.selected[1].id() != app.id() {
		t.Fatalf("save/reorder did not persist: %+v", reloaded.selected)
	}
	invalid := shortcutEdit{Name: "Bad", Kind: "website", Target: "file:///C:/private.txt"}
	s.shortcutAction(studioAction{Action: "shortcut-save", Shortcut: &invalid})
	if len(settings.selected) != 2 || s.feedback == "" {
		t.Fatal("invalid URL was accepted")
	}
}
