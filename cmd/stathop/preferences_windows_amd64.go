package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"stathop/internal/translation"
	"stathop/internal/userdata"
)

// Choices made in Settings and Inbox that would otherwise reset with the app.
// A file without a language keeps the default, English.
type desktopPreferences struct {
	English      *bool                       `json:"english,omitempty"`
	Output       *translation.LanguageOption `json:"output,omitempty"`
	SessionHours int                         `json:"sessionHours,omitempty"`
	desktopOptions
}

func desktopPreferencesPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "preferences.json")
	}
	return ""
}

func (d *desktop) restorePreferences(path string) {
	d.english = true
	d.preferencesPath = path
	d.options = defaultOptions()
	defer d.publishOptions()
	b, err := os.ReadFile(path)
	saved := desktopPreferences{desktopOptions: defaultOptions()}
	if err != nil || len(b) > 8192 || json.Unmarshal(b, &saved) != nil {
		return
	}
	d.options = saved.desktopOptions.repaired()
	d.locked = d.options.LockMinutes > 0
	if saved.English != nil {
		d.english = *saved.English
	}
	if saved.Output != nil {
		d.output.Restore(*saved.Output)
	}
	if length := time.Duration(saved.SessionHours) * time.Hour; slices.Contains(desktopSessionLengths[:], length) {
		d.nextLifetime = length
	}
}

func (d *desktop) writePreferences() error {
	saved := desktopPreferences{English: &d.english, SessionHours: int(d.nextLifetime / time.Hour), desktopOptions: d.options}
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
