package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"syncvoice/internal/receiver"
	"syncvoice/internal/translation"
)

func TestPreferencesSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "SyncVoice", "preferences.json")
	first := &desktop{nextLifetime: receiver.SessionLifetime}
	first.restorePreferences(path)
	if !first.english || first.output.Selected() != translation.Original || first.nextLifetime != receiver.SessionLifetime {
		t.Fatal("a new installation should use the defaults")
	}
	first.english, first.nextLifetime = false, desktopSessionLengths[len(desktopSessionLengths)-1]
	first.output.Restore(translation.LanguageOption{Code: "ja", Name: "Japanese", NameVI: "Tiếng Nhật"})
	first.savePreferences()

	second := &desktop{nextLifetime: receiver.SessionLifetime}
	second.restorePreferences(path)
	if second.english || second.nextLifetime != first.nextLifetime {
		t.Fatalf("restored language %v and duration %v", second.english, second.nextLifetime)
	}
	// LibreTranslate usually answers after StatHop has started.
	status := second.output.Status()
	if status.Selected != "ja" || len(status.Options) != 1 || !status.Options[0].Unavailable || status.Options[0].NameVI != "Tiếng Nhật" {
		t.Fatalf("restored output = %+v", status)
	}

	second.english = true
	second.output.Select(translation.Original)
	second.savePreferences()
	third := &desktop{}
	third.restorePreferences(path)
	if !third.english || third.output.Selected() != translation.Original {
		t.Fatal("returning to the defaults should also be saved")
	}
}

func TestPreferencesIgnoreInvalidFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	for _, content := range []string{"", "{", `{"output":{"code":"auto"},"sessionHours":9999}`, `{"output":{"code":" ja "},"sessionHours":-1}`, `{"sessionHours":0}`} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		d := &desktop{nextLifetime: 5 * time.Hour}
		d.restorePreferences(path)
		if !d.english || d.output.Selected() != translation.Original || d.nextLifetime != 5*time.Hour {
			t.Errorf("%q changed the defaults", content)
		}
	}
}
