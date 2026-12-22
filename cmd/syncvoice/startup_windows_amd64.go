package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/lxn/walk"
	"golang.org/x/sys/windows"
)

const backgroundArgument = "--background"

// Keep reading the existing Windows startup preference when upgrading to StatHop.
const startupShortcutName = "SyncVoice.lnk"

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
