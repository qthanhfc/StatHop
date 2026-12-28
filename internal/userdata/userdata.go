// Package userdata names the folders of StatHop on this computer, and brings
// along what an earlier version saved when the app was still called SyncVoice.
package userdata

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	name   = "StatHop"
	before = "SyncVoice"
	// settled is the file that says that a version has worked with the folder.
	settled = ".settled"
)

// Other programs may write these files. The ones set up long ago write them to
// the old folder, where a copy of them would soon be out of date.
var fromOthers = []string{"hardware-sensors.json", "phone-ai-usage.json"}

// Settings is the folder for settings. As long as Move has not succeeded, it is
// the one with the old name.
func Settings() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if !folder(filepath.Join(root, name)) && folder(filepath.Join(root, before)) {
		return filepath.Join(root, before), nil
	}
	return filepath.Join(root, name), nil
}

// Cache is the folder for files that can be made again.
func Cache() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, name), nil
}

// FromOthers finds a file that other programs write for StatHop.
func FromOthers(file string) string {
	root, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	found, old := filepath.Join(root, name, file), filepath.Join(root, before, file)
	if previous, err := os.Stat(old); err == nil {
		if current, err := os.Stat(found); err != nil || current.ModTime().Before(previous.ModTime()) {
			return old
		}
	}
	return found
}

// Move copies the settings of an earlier version to the new folder. Only one
// StatHop may run at that time. The old folder stays as it is: an update that
// does not work returns to the old version, which knows no other folder. Until
// Settle, each start therefore copies again.
func Move() error {
	if root, err := os.UserCacheDir(); err == nil && !folder(filepath.Join(root, name)) {
		_ = os.Rename(filepath.Join(root, before), filepath.Join(root, name))
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	from, to := filepath.Join(root, before), filepath.Join(root, name)
	if !folder(from) {
		return nil
	}
	if _, err = os.Stat(filepath.Join(to, settled)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	stage, err := os.MkdirTemp(root, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = copyFolder(from, stage); err != nil {
		return err
	}
	if err = os.RemoveAll(to); err != nil {
		return err
	}
	return os.Rename(stage, to)
}

// Settle ends the move: this version works and its folder is the right one.
func Settle() error {
	dir, err := Settings()
	if err != nil || filepath.Base(dir) != name {
		return err
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, settled), os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return file.Close()
}

func folder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func copyFolder(from, to string) error {
	from, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(from, path)
		if err != nil || slices.Contains(fromOthers, relative) {
			return err
		}
		info, err := os.Stat(path) // A link counts as the file behind it.
		if err != nil {
			return err
		}
		target := filepath.Join(to, relative)
		switch {
		case entry.IsDir():
			return os.MkdirAll(target, 0o700)
		case !info.Mode().IsRegular():
			return nil
		}
		return copyFile(path, target, info)
	})
}

func copyFile(from, to string, info fs.FileInfo) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if err = errors.Join(err, target.Close()); err != nil {
		return err
	}
	// The list of backups and the clean-up of logs go by the date.
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}
