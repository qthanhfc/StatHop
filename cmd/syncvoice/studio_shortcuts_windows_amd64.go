package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type shortcutEdit struct {
	ID, Name, Kind, Target, Color string
	WorkingDir, Arguments         string
	Glyph                         string
	Packaged                      bool
	Confirm                       bool
}

var shortcutKeys = map[string][]uint16{
	"switch-window": {win.VK_MENU, win.VK_TAB},
	"task-view":     {win.VK_LWIN, win.VK_TAB},
	"show-desktop":  {win.VK_LWIN, 'D'},
	"copy":          {win.VK_CONTROL, 'C'},
	"paste":         {win.VK_CONTROL, 'V'},
	"undo":          {win.VK_CONTROL, 'Z'},
}

func validateShortcut(edit shortcutEdit) bool {
	if len([]rune(strings.TrimSpace(edit.Name))) == 0 || len([]rune(edit.Name)) > 80 {
		return false
	}
	if !slices.Contains([]string{"", "gray", "blue", "purple", "teal", "yellow"}, edit.Color) {
		return false
	}
	switch edit.Kind {
	case "app":
		if len(edit.Arguments) > 2048 || strings.ContainsRune(edit.Arguments, '\x00') || strings.ContainsRune(edit.WorkingDir, '\x00') {
			return false
		}
		if edit.WorkingDir != "" {
			if !filepath.IsAbs(edit.WorkingDir) {
				return false
			}
			info, err := os.Stat(edit.WorkingDir)
			if err != nil || !info.IsDir() {
				return false
			}
		}
		return true
	case "website":
		u, err := url.Parse(edit.Target)
		return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && len(edit.Target) <= 2048
	case "keys", "command":
		_, ok := shortcutKeys[edit.Target]
		return ok
	}
	return false
}

func launchShortcut(app windowsMediaApp) error {
	switch app.Kind {
	case "", "app":
		return launchWindowsMediaApp(app)
	case "website":
		if !validateShortcut(shortcutEdit{Name: app.Name, Kind: app.Kind, Target: app.Target, Color: app.Color}) {
			return errors.New("invalid website")
		}
		target, err := windows.UTF16PtrFromString(app.Target)
		if err != nil {
			return err
		}
		return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), target, nil, nil, win.SW_SHOWNORMAL)
	case "keys", "command":
		keys, ok := shortcutKeys[app.Target]
		if !ok {
			return errors.New("unknown shortcut")
		}
		if modifierHeld() {
			return errors.New("modifier held")
		}
		var events []input
		for _, key := range keys {
			events = append(events, input{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: key}})
		}
		for i := len(keys) - 1; i >= 0; i-- {
			events = append(events, input{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: keys[i], flags: keyEventUp}})
		}
		if sendKeyboardInputs(events) != len(events) {
			var releases []input
			for i := len(keys) - 1; i >= 0; i-- {
				releases = append(releases, input{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: keys[i], flags: keyEventUp}})
			}
			sendKeyboardInputs(releases)
			return errors.New("keyboard input incomplete")
		}
		return nil
	}
	return errors.New("unknown shortcut type")
}

func (s *studioView) shortcutAction(r studioAction) {
	if s.page != "remote" || s.owner.mediaApps == nil {
		return
	}
	settings := s.owner.mediaApps
	settings.mu.RLock()
	apps := slices.Clone(settings.selected)
	settings.mu.RUnlock()
	index := slices.IndexFunc(apps, func(app windowsMediaApp) bool { return app.id() == r.Key })
	var err error
	switch r.Action {
	case "shortcut-save":
		if r.Shortcut == nil || !validateShortcut(*r.Shortcut) {
			err = errors.New("invalid shortcut")
			break
		}
		edit := r.Shortcut
		if edit.ID != r.Key {
			err = errors.New("shortcut mismatch")
			break
		}
		if edit.Kind == "app" && (index < 0 || apps[index].Kind != "" && apps[index].Kind != "app") {
			err = errors.New("app not selected")
			break
		}
		if index < 0 {
			if edit.ID != "" {
				err = errors.New("shortcut removed")
				break
			}
			var id [16]byte
			if _, err = rand.Read(id[:]); err != nil {
				break
			}
			apps = append(apps, windowsMediaApp{ParsingName: "stathop:" + hex.EncodeToString(id[:]), Kind: edit.Kind})
			index = len(apps) - 1
		}
		app := &apps[index]
		if app.PackageID != "" && (edit.WorkingDir != "" || edit.Arguments != "") {
			err = errors.New("packaged app")
			break
		}
		if app.Kind != "" && app.Kind != edit.Kind || app.Kind == "" && edit.Kind != "app" {
			err = errors.New("shortcut type changed")
			break
		}
		app.Name, app.Kind, app.Target, app.Color, app.Confirm = strings.TrimSpace(edit.Name), edit.Kind, strings.TrimSpace(edit.Target), edit.Color, edit.Confirm
		app.WorkingDir, app.Arguments = strings.TrimSpace(edit.WorkingDir), edit.Arguments
	case "shortcut-move":
		if index < 0 {
			err = errors.New("shortcut removed")
			break
		}
		other := index
		if r.Value == "up" {
			other--
		} else if r.Value == "down" {
			other++
		} else {
			err = errors.New("invalid direction")
			break
		}
		if other < 0 || other >= len(apps) {
			return
		}
		apps[index], apps[other] = apps[other], apps[index]
	default:
		return
	}
	if err == nil {
		err = settings.save(apps)
	}
	if err != nil {
		s.feedback = s.owner.text("Không lưu được lối tắt. Kiểm tra tên và nội dung.", "Could not save the shortcut. Check its name and target.")
	} else {
		s.feedback = ""
	}
}
