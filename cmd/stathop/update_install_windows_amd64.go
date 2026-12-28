package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/lxn/walk"
	"golang.org/x/sys/windows"

	"stathop/internal/updates"
	"stathop/internal/userdata"
)

const (
	// The new version signals the event in this argument once it works.
	updatedArgument      = "--updated="
	updateFailedArgument = "--update-failed"
	updateEventPrefix    = `Local\StatHop-updated-`
	// A crash within this time brings the old version back.
	updateTrial   = 5 * time.Second
	updateTimeout = 2 * time.Minute
)

type launchOptions struct {
	background   bool
	updated      string // event name, set when an update just started this process
	updateFailed bool
}

func readLaunchOptions(arguments []string) launchOptions {
	if len(arguments) != 1 {
		return launchOptions{}
	}
	event, updated := strings.CutPrefix(arguments[0], updatedArgument)
	if updated && strings.HasPrefix(event, updateEventPrefix) {
		return launchOptions{updated: event}
	}
	return launchOptions{background: arguments[0] == backgroundArgument, updateFailed: arguments[0] == updateFailedArgument}
}

// installUpdate downloads and checks the new version while StatHop stays in use.
func (d *desktop) installUpdate() {
	view, o := &d.updateView, &d.dashboard.overview
	offer := view.state.Package
	if view.installing || offer == nil || o.ctx == nil {
		return
	}
	program, err := os.Executable()
	if err != nil {
		d.updateProblem(err)
		return
	}
	view.installing, view.percent, view.problem = true, 0, ""
	d.studio.feedback = ""
	d.renderUpdate()
	d.logger().Info("update download started", "version", offer.Tag)
	ctx := o.ctx
	go func() {
		next, err := offer.Prepare(ctx, program, func(percent int) {
			d.onUI(func() {
				view.percent = percent
				d.renderUpdate()
			})
		})
		if ctx.Err() != nil {
			if next != nil {
				next.Discard()
			}
			return
		}
		d.onUI(func() {
			if err != nil {
				d.updateProblem(err)
				return
			}
			if !d.confirmUpdateRestart() {
				next.Discard()
				view.installing = false
				d.renderUpdate()
				return
			}
			d.logger().Info("update ready", "version", offer.Tag)
			d.quitThen(next)
		})
	}()
}

func (d *desktop) updateProblem(err error) {
	d.logger().Warn("update failed", "error", err)
	d.updateView.installing = false
	d.updateView.problem = d.text("Chưa cập nhật được. Hãy thử lại hoặc bấm Tải cập nhật.",
		"Could not update. Try again or choose Download update.")
	d.updateView.blocked = errors.Is(err, updates.ErrFolder)
	if d.updateView.blocked {
		d.updateView.problem = d.text("Không ghi được vào thư mục chứa StatHop. Hãy bấm Tải cập nhật rồi thay tệp.",
			"StatHop cannot write to its folder. Choose Download update, then replace the file.")
	}
	d.studio.feedback = d.updateView.problem // The page in use may not be Settings.
	d.renderUpdate()
}

// confirmUpdateRestart asks only when the restart would interrupt something.
func (d *desktop) confirmUpdateRestart() bool {
	server := d.server
	if server == nil {
		return true
	}
	interrupts := server.RemoteControlActive()
	for _, device := range server.Devices() {
		// A phone without Remember needs a new QR code after the restart.
		if connection, ok := server.DeviceConnection(device.ID); ok && connection.Online && !connection.Remembered {
			interrupts = true
		}
	}
	if !interrupts {
		return true
	}
	return walk.MsgBox(d.window, "StatHop", d.text(
		"Đã tải xong bản mới. StatHop sẽ đóng rồi tự mở lại, nên việc đang làm trên điện thoại sẽ dừng. Điện thoại chưa được ghi nhớ cần quét lại mã QR.\n\nCập nhật ngay?",
		"The new version is ready. StatHop will close and open again, which stops what your phone is doing. A phone that is not remembered must scan the QR code again.\n\nUpdate now?"),
		walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes
}

// afterLaunch reports the result of an update and removes the old version.
func (d *desktop) afterLaunch(ctx context.Context, launch launchOptions) {
	program, err := os.Executable()
	if err != nil {
		return
	}
	settle := func() {
		if err := userdata.Settle(); err != nil {
			d.logger().Warn("settings folder", "error", err)
		}
	}
	if launch.updated == "" {
		go updates.CleanUp(program)
		settle()
	}
	switch {
	case launch.updateFailed:
		d.logger().Error("the new version did not start; the old one is back")
		d.onUI(func() {
			walk.MsgBox(d.window, "StatHop", fmt.Sprintf(d.text(
				"Bản mới chưa chạy được trên máy này. StatHop đã quay về %s, mọi thiết lập vẫn như cũ.",
				"The new version does not work on this PC yet. StatHop returned to %s and your settings are unchanged."), updates.Version),
				walk.MsgBoxOK|walk.MsgBoxIconWarning)
		})
	case launch.updated != "":
		go func() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(updateTrial):
			}
			// Ask the window, because a frozen one is not a working version.
			d.onUI(func() {
				if err := signalUpdated(launch.updated); err != nil {
					d.logger().Warn("update event", "error", err)
				} else {
					settle()
				}
				d.logger().Info("update finished", "version", updates.Version)
				_ = d.tray.ShowInfo("StatHop", fmt.Sprintf(d.text("Đã cập nhật lên %s.", "Updated to %s."), updates.Version))
				go func() {
					// The old version still closes, and it cannot be deleted while it runs.
					for range 60 {
						select {
						case <-ctx.Done():
							return
						case <-time.After(2 * time.Second):
						}
						if !updates.CleanUp(program) {
							return
						}
					}
				}()
			})
		}()
	}
}

func signalUpdated(name string) error {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, path)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	return windows.SetEvent(event)
}

// finishUpdate runs after StatHop has closed everything. It puts the new
// version in place, waits until it works, and otherwise returns to this one.
func finishUpdate(next *updates.Replacement, trial time.Duration) {
	err := next.Apply()
	if err == nil {
		if err = startUpdated(startProgram(next.Program()), trial); err == nil {
			return
		}
		if undo := next.Rollback(); undo != nil {
			walk.MsgBox(nil, "StatHop", "StatHop chưa cập nhật được. Hãy tải lại tại github.com/qthanhfc/StatHop/releases. Mọi thiết lập vẫn còn.\n"+
				"The update failed. Download StatHop again at github.com/qthanhfc/StatHop/releases. Your settings are safe.\n\n"+
				errors.Join(err, undo).Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}
	}
	_ = startProgram(next.Program(), updateFailedArgument).Start()
}

func startProgram(program string, arguments ...string) *exec.Cmd {
	command := exec.Command(program, arguments...)
	command.Dir = filepath.Dir(program)
	return command
}

// startUpdated starts the new version and waits until it works.
func startUpdated(command *exec.Cmd, timeout time.Duration) error {
	name := updateEventPrefix + rand.Text()
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 1, 0, path)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	command.Args = append(command.Args, updatedArgument+name)
	if err := command.Start(); err != nil {
		return err
	}
	// The new window may come to the front, as after a normal launch.
	allowSetForegroundWindow.Call(uintptr(command.Process.Pid))
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	works := make(chan struct{})
	go func() {
		if result, err := windows.WaitForSingleObject(event, uint32(timeout.Milliseconds())); err == nil && result == windows.WAIT_OBJECT_0 {
			close(works)
		}
	}()
	select {
	case <-works:
		return nil
	case err := <-ended:
		return err // Someone may also have closed the new version, which is fine.
	case <-time.After(timeout):
		return nil // It still runs, for example on a very slow PC.
	}
}
