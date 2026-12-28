package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/lxn/walk"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const backgroundArgument = "--background"

const (
	startupShortcutName    = "StatHop.lnk"
	oldStartupShortcutName = "SyncVoice.lnk" // Versions up to 1.0.
	// Windows keeps here, by file name, what somebody turned off in Task Manager.
	startupApproved = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder`
)

// renameStartupShortcut keeps starting with Windows as an earlier version set it up.
func renameStartupShortcut() error {
	path, err := startupShortcutPath(0)
	if err != nil {
		return nil // There is no such folder, so there is no shortcut either.
	}
	return renameShortcut(filepath.Join(filepath.Dir(path), oldStartupShortcutName), path, startupApproved)
}

func renameShortcut(old, path, approved string) error {
	if _, err := os.Stat(old); err != nil {
		return nil
	}
	if key, err := registry.OpenKey(registry.CURRENT_USER, approved, registry.QUERY_VALUE|registry.SET_VALUE); err == nil {
		defer key.Close()
		if state, _, err := key.GetBinaryValue(filepath.Base(old)); err == nil {
			if err = key.SetBinaryValue(filepath.Base(path), state); err != nil {
				return err
			}
			defer key.DeleteValue(filepath.Base(old))
		}
	}
	return os.Rename(old, path)
}

func (d *desktop) refreshStartupAction() {
	path, err := startupShortcutPath(0)
	if err == nil {
		_, err = os.Stat(path)
	}
	d.startupAction.SetChecked(err == nil)
}

func (d *desktop) toggleStartup() {
	d.rememberStartup = false
	enabled := d.startupAction.Checked()
	var executable string
	var err error
	if enabled {
		executable, err = os.Executable()
	}
	if err == nil {
		err = setStartupForUser(executable, enabled)
	}
	if err != nil {
		d.refreshStartupAction()
		walk.MsgBox(d.window, "StatHop", d.text("Không đổi được tùy chọn khởi động cùng Windows.",
			"Could not change the Windows startup setting.")+"\n\n"+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func (d *desktop) enableRememberedStartup() error {
	executable, err := os.Executable()
	if err == nil {
		err = setStartupForUser(executable, true)
	}
	d.refreshStartupAction()
	return err
}

func startupShortcutPath(flags uint32) (string, error) {
	folder, err := windows.KnownFolderPath(windows.FOLDERID_Startup, flags)
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, startupShortcutName), nil
}

func setStartupForUser(executable string, enabled bool) error {
	var flags uint32
	if enabled {
		flags = windows.KF_FLAG_CREATE
	}
	path, err := startupShortcutPath(flags)
	if err != nil {
		return err
	}
	return setStartupShortcut(path, executable, enabled)
}

func setStartupShortcut(path, executable string, enabled bool) error {
	if enabled {
		return saveShortcut(path, executable, backgroundArgument)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
