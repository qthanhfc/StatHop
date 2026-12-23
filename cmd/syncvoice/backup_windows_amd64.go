package main

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	autoBackupPattern = "stathop-auto-*.json"
	autoBackupKeep    = 14
	autoBackupRetry   = time.Hour
)

// desktopBackup writes one settings file a day while StatHop runs.
type desktopBackup struct {
	last, next time.Time
	failed     bool
}

func (d *desktop) backupDir() string {
	if d.options.BackupDir != "" {
		return d.options.BackupDir
	}
	return configBackupDir()
}

func autoBackupName(now time.Time) string {
	return "stathop-auto-" + now.Format(time.DateOnly) + ".json"
}

func (d *desktop) findLastBackup() {
	d.autoBackup.last = time.Time{}
	files, _ := filepath.Glob(filepath.Join(escapeGlob(d.backupDir()), autoBackupPattern))
	for _, file := range files {
		if info, err := os.Stat(file); err == nil && info.ModTime().After(d.autoBackup.last) {
			d.autoBackup.last = info.ModTime()
		}
	}
}

// escapeGlob is not needed on Windows, where [ ] in a folder name is the only
// special pattern: it matches itself inside brackets.
func escapeGlob(dir string) string {
	var out []rune
	for _, char := range dir {
		if char == '[' {
			out = append(out, '[', '[', ']')
		} else {
			out = append(out, char)
		}
	}
	return string(out)
}

// tickBackup runs every second and does nothing until the next backup is due.
func (d *desktop) tickBackup(now time.Time) {
	b := &d.autoBackup
	if d.options.BackupOff || now.Before(b.next) {
		return
	}
	b.next = now.Add(autoBackupRetry)
	if _, err := os.Stat(filepath.Join(d.backupDir(), autoBackupName(now))); err == nil && !b.failed {
		return
	}
	d.backupNow(now)
}

// backupNow replaces today's file, so a day never takes more than one place.
func (d *desktop) backupNow(now time.Time) error {
	dir := d.backupDir()
	err := os.ErrNotExist
	if dir != "" {
		err = writeConfig(filepath.Join(dir, autoBackupName(now)), d.exportConfig(now))
	}
	b := &d.autoBackup
	b.failed = err != nil
	if err != nil {
		d.logger().Error("daily settings backup failed", "error", err)
		return err
	}
	b.last = now
	old, _ := filepath.Glob(filepath.Join(escapeGlob(dir), autoBackupPattern))
	slices.Sort(old)
	for _, path := range old[:max(0, len(old)-autoBackupKeep)] {
		_ = os.Remove(path)
	}
	d.logger().Info("settings backed up")
	return nil
}

func (d *desktop) backupAction() {
	if d.backupNow(time.Now()) != nil {
		d.setStatus("Không sao lưu được cấu hình. Chọn thư mục khác rồi thử lại.", "Could not back up the settings. Choose another folder and try again.")
		return
	}
	d.setStatus("Đã sao lưu cấu hình. Bản sao không chứa khóa hay mật khẩu.", "Settings backed up. The copy has no keys or passwords.")
}

func (d *desktop) chooseBackupDir() {
	picker := walk.FileDialog{Title: d.text("Chọn thư mục sao lưu", "Choose the backup folder"), FilePath: d.backupDir()}
	accepted, err := picker.ShowBrowseFolder(d.window)
	if err != nil {
		d.setStatus("Không mở được trình chọn thư mục.", "Could not open the folder picker.")
		return
	}
	if accepted {
		d.setBackupDir(picker.FilePath)
	}
}

// setBackupDir proves that the folder accepts files before it is kept.
func (d *desktop) setBackupDir(dir string) {
	previous := d.options.BackupDir
	if dir == configBackupDir() {
		dir = ""
	}
	d.options.BackupDir = dir
	if d.backupNow(time.Now()) != nil {
		d.options.BackupDir = previous
		d.autoBackup.failed = false
		d.setStatus("Không ghi được vào thư mục này. Hãy chọn thư mục khác.", "This folder is not writable. Choose another one.")
		return
	}
	d.savePreferences()
	d.setStatus("Đã đổi thư mục và lưu một bản sao vào đó.", "Folder changed, with a first copy saved in it.")
}

func (d *desktop) openBackupDir() {
	dir := d.backupDir()
	err := os.ErrNotExist
	if dir != "" {
		if err = os.MkdirAll(dir, 0700); err == nil {
			err = windows.ShellExecute(windows.Handle(d.window.Handle()), windows.StringToUTF16Ptr("open"),
				windows.StringToUTF16Ptr(dir), nil, nil, win.SW_SHOWNORMAL)
		}
	}
	if err != nil {
		d.setStatus("Không mở được thư mục sao lưu.", "Could not open the backup folder.")
	}
}
