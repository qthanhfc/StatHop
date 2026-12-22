package imagestore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFolderChoicePersistsAndMissingCustomFolderStaysSelected(t *testing.T) {
	dir := t.TempDir()
	preferred := filepath.Join(dir, "Pictures", "SyncVoice")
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

func TestReceivingFolderKeepsTheOneCreatedBeforeTheRename(t *testing.T) {
	pictures := t.TempDir()
	if got := ReceivingFolder(pictures); got != filepath.Join(pictures, "StatHop") {
		t.Fatal(got)
	}
	previous := filepath.Join(pictures, "SyncVoice")
	if err := os.WriteFile(previous, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got := ReceivingFolder(pictures); got != filepath.Join(pictures, "StatHop") {
		t.Fatal("a file is not a receiving folder")
	}
	if err := os.Remove(previous); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(previous, 0700); err != nil {
		t.Fatal(err)
	}
	if got := ReceivingFolder(pictures); got != previous {
		t.Fatal(got)
	}
}
