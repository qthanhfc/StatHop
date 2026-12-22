package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"syncvoice/internal/translation"
)

// Choices made in Settings and Inbox that would otherwise reset with the app.
type desktopPreferences struct {
	English      bool                        `json:"english,omitempty"`
	Output       *translation.LanguageOption `json:"output,omitempty"`
	SessionHours int                         `json:"sessionHours,omitempty"`
}

func desktopPreferencesPath() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "SyncVoice", "preferences.json")
	}
	return ""
}

func (d *desktop) restorePreferences(path string) {
	d.preferencesPath = path
	b, err := os.ReadFile(path)
	var saved desktopPreferences
	if err != nil || len(b) > 4096 || json.Unmarshal(b, &saved) != nil {
		return
	}
	d.english = saved.English
	if saved.Output != nil {
		d.output.Restore(*saved.Output)
	}
	if length := time.Duration(saved.SessionHours) * time.Hour; slices.Contains(desktopSessionLengths[:], length) {
		d.nextLifetime = length
	}
}

func (d *desktop) writePreferences() error {
	saved := desktopPreferences{English: d.english, SessionHours: int(d.nextLifetime / time.Hour)}
	if option := d.output.Choice(); option.Code != "" {
		saved.Output = &option
	}
	return writeOverviewJSON(d.preferencesPath, saved)
}

func (d *desktop) savePreferences() {
	if d.writePreferences() != nil {
		d.setStatus("Chưa lưu được lựa chọn. StatHop sẽ dùng lựa chọn này đến khi thoát.",
			"Could not save this choice. StatHop will use it until you quit.")
	}
}
