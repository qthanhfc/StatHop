package imagestore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFolderChoicePersistsAndMissingCustomFolderStaysSelected(t *testing.T) {
	dir := t.TempDir()
	preferred := filepath.Join(dir, "Pictures", "StatHop")
	config := filepath.Join(dir, "config", "image-folder")
	settings := loadSettings(config, preferred)
	if settings.Folder().Path != preferred || !settings.Folder().create {
		t.Fatal(settings.Folder())
	}
	selected := t.TempDir()
	if err := settings.Select(selected); err != nil {
		t.Fatal(err)
	}
	settings = loadSettings(config, preferred)
	if settings.Folder().Path != selected || settings.Folder().create {
		t.Fatal(settings.Folder())
	}
	if err := os.Remove(selected); err != nil {
		t.Fatal(err)
	}
	if err := settings.Select("relative"); err == nil || settings.Folder().Path != selected {
		t.Fatal("invalid folder selection replaced the existing preference")
	}
}
