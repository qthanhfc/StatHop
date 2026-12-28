package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"stathop/internal/applog"
	"stathop/internal/updates"
	"stathop/internal/userdata"
)

type desktopLog struct {
	dir    string
	log    *slog.Logger
	closer io.Closer
	// sources holds the last result of each source, so only changes are logged.
	sources map[string]bool
}

func desktopLogDir() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "logs")
	}
	return ""
}

func (d *desktop) openLog(dir string) {
	if dir == "" {
		return
	}
	d.logs.dir = dir
	log, closer, err := applog.Open(dir)
	if err != nil {
		return
	}
	d.logs.log, d.logs.closer = log, closer
	if crash, err := applog.OpenCrash(dir); err == nil {
		_ = debug.SetCrashOutput(crash, debug.CrashOptions{})
		crash.Close()
	}
	version := windows.RtlGetVersion()
	log.Info("StatHop started", "version", updates.Version, "windows", version.BuildNumber)
}

func (d *desktop) closeLog() {
	if d.logs.closer != nil {
		d.logger().Info("StatHop closed")
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		d.logs.closer.Close()
	}
}

func (d *desktop) logger() *slog.Logger {
	if d.logs.log == nil {
		return applog.Discard
	}
	return d.logs.log
}

func (d *desktop) logSource(key string, ok bool, problem error) {
	if previous, known := d.logs.sources[key]; known && previous == ok {
		return
	}
	if d.logs.sources == nil {
		d.logs.sources = make(map[string]bool)
	}
	d.logs.sources[key] = ok
	if ok {
		d.logger().Info("source available", "source", key)
		return
	}
	attrs := []any{"source", key}
	if problem != nil {
		attrs = append(attrs, "error", problem)
	}
	d.logger().Warn("source unavailable", attrs...)
}

func (d *desktop) openLogFolder() {
	err := os.ErrNotExist
	if d.logs.dir != "" {
		if err = os.MkdirAll(d.logs.dir, 0700); err == nil {
			err = windows.ShellExecute(windows.Handle(d.window.Handle()), windows.StringToUTF16Ptr("open"),
				windows.StringToUTF16Ptr(d.logs.dir), nil, nil, win.SW_SHOWNORMAL)
		}
	}
	if err != nil {
		d.setStatus("Không mở được thư mục nhật ký.", "Could not open the log folder.")
	}
}
