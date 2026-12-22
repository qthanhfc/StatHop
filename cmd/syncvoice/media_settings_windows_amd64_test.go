package main

import (
	"path/filepath"
	"slices"
	"testing"

	"syncvoice/internal/receiver"
)

func TestMediaAppSelectionPersistsAcrossSearchAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "media-apps.json")
	catalog := []windowsMediaApp{
		{Name: "Character Map", ParsingName: "Microsoft.Windows.CharacterMap"},
		{Name: "Calculator", ParsingName: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", PackageID: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"},
	}
	settings := loadWindowsMediaSettings(path)
	model := newMediaAppChooser(catalog, settings.selected, false)
	model.filter("character")
	if model.RowCount() != 1 || model.SetChecked(0, true) != nil {
		t.Fatal("could not select a filtered app")
	}
	model.filter("CALC")
	if model.RowCount() != 1 || model.SetChecked(0, true) != nil || !slices.Equal(model.selected(), catalog) {
		t.Fatal("filtering changed the prior choice")
	}
	if err := settings.save(model.selected()); err != nil {
		t.Fatal(err)
	}
	reopened := loadWindowsMediaSettings(path)
	model = newMediaAppChooser(catalog, reopened.selected, true)
	if !model.Checked(0) || !model.Checked(1) {
		t.Fatal("saved choices did not appear when reopened")
	}
	if model.SetChecked(0, false) != nil || reopened.save(model.selected()) != nil {
		t.Fatal("could not remove a pinned app")
	}
	if reopened.launch(catalog[0].id()) != receiver.MediaAppUnavailable || reopened.icon(catalog[0].id()) != nil {
		t.Fatal("a removed app was still available to the phone")
	}
	model = newMediaAppChooser(catalog[:1], reopened.selected, true)
	model.filter("calc")
	if model.RowCount() != 1 || model.Value(0, 1) != "Not listed" || model.selectedCount() != 1 {
		t.Fatal("a saved app disappeared when the catalog did not list it")
	}
}
