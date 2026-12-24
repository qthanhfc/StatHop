package main

import (
	"context"
	"fmt"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/updates"
)

type windowsUpdateView struct {
	state    updates.Status
	status   *walk.TextLabel
	panel    *walk.Composite
	message  *walk.TextLabel
	changes  *walk.PushButton
	download *walk.PushButton
	install  *walk.PushButton
	// While installing, percent is how much has been downloaded.
	installing bool
	percent    int
	problem    string
	blocked    bool   // StatHop may not write to its folder.
	told       string // version that a balloon already announced
}

func (d *desktop) updateWidgets() declarative.Composite {
	d.updateView.state = updates.Initial()
	return declarative.Composite{
		Layout: declarative.VBox{MarginsZero: true, Spacing: 6},
		Children: []declarative.Widget{
			declarative.TextLabel{AssignTo: &d.updateView.status},
			declarative.Composite{
				AssignTo: &d.updateView.panel,
				Layout:   declarative.VBox{MarginsZero: true, Spacing: 6},
				Children: []declarative.Widget{
					declarative.TextLabel{AssignTo: &d.updateView.message},
					declarative.Composite{
						Layout: declarative.HBox{MarginsZero: true, Spacing: 8},
						Children: []declarative.Widget{
							declarative.PushButton{AssignTo: &d.updateView.install, OnClicked: d.installUpdate},
							declarative.PushButton{AssignTo: &d.updateView.changes, OnClicked: func() { d.openUpdateURL(d.updateView.state.ReleaseURL) }},
							declarative.PushButton{AssignTo: &d.updateView.download, OnClicked: func() { d.openUpdateURL(d.updateView.state.DownloadURL) }},
						},
					},
				},
			},
		},
	}
}

const (
	updateInterval = 24 * time.Hour
	updateRetry    = 4 * time.Hour
)

// updateDue uses the clock on the wall, because timers stand still while the PC
// sleeps.
func updateDue(now, last time.Time, state updates.State) bool {
	age := now.Round(0).Sub(last.Round(0))
	if state == updates.Unavailable {
		return age >= updateRetry || age < 0
	}
	return state != updates.Development && (age >= updateInterval || age < 0)
}

// checkForUpdates looks at launch and then once a day.
func (d *desktop) checkForUpdates(ctx context.Context) {
	d.tray.MessageClicked().Attach(func() {
		d.openStudioPage("settings")
	})
	beta := make(chan bool, 1)
	beta <- d.options.Beta
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		var last time.Time
		var state updates.State
		for {
			if state == "" || updateDue(time.Now(), last, state) {
				if state != "" {
					d.onUI(func() { beta <- d.options.Beta })
				}
				select {
				case <-ctx.Done():
					return
				case channel := <-beta:
					found := updates.Check(ctx, channel)
					if ctx.Err() != nil {
						return
					}
					state, last = found.State, time.Now()
					d.onUI(func() { d.foundUpdate(found, channel) })
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (d *desktop) foundUpdate(found updates.Status, beta bool) {
	view := &d.updateView
	d.logger().Info("update check", "state", found.State)
	if view.installing || beta != d.options.Beta ||
		// A known version stays on offer while GitHub does not answer.
		found.State == updates.Unavailable && view.state.State == updates.Available {
		return
	}
	view.state = found
	d.renderUpdate()
	if found.State != updates.Available || view.told == found.LatestVersion {
		return
	}
	view.told = found.LatestVersion
	// The sidebar still shows the version if Windows suppresses the balloon.
	_ = d.tray.ShowInfo("StatHop", fmt.Sprintf(d.text(
		"Đã có StatHop %s. Mở StatHop để cập nhật.",
		"StatHop %s is available. Open StatHop to update."), found.LatestVersion))
}

func (d *desktop) checkUpdatesNow() {
	s, o := &d.studio, &d.dashboard.overview
	if s.checking || d.updateView.installing || o.ctx == nil || d.updateView.state.State == updates.Checking {
		return
	}
	s.checking = true
	beta := d.options.Beta
	go func() {
		status := updates.Check(o.ctx, beta)
		d.onUI(func() {
			s.checking = false
			if d.updateView.installing {
				return
			}
			d.updateView.state, d.updateView.problem = status, ""
			d.renderUpdate()
			s.refresh()
			if beta != d.options.Beta {
				d.checkUpdatesNow() // The channel changed while GitHub answered.
			}
		})
	}()
}

func (d *desktop) renderUpdate() {
	view := &d.updateView
	version := "StatHop " + view.state.CurrentVersion
	var status string
	switch view.state.State {
	case updates.Checking:
		status = version + d.text(" · Đang kiểm tra phiên bản…", " · Checking for updates…")
	case updates.Current:
		status = version + d.text(" · Chưa có bản cập nhật mới.", " · No newer update available.")
	case updates.Unavailable:
		status = version + d.text(" · Chưa kiểm tra được bản mới. Sẽ thử lại sau.",
			" · Could not check for updates. Will try again later.")
	case updates.Development:
		status = d.text("StatHop · Bản phát triển", "StatHop · Development build")
	case updates.Available:
		status = d.text("Đang dùng ", "Running ") + version + "."
	}
	view.status.SetText(status)
	view.panel.SetVisible(view.state.State == updates.Available)
	view.message.SetText(d.updateMessage())
	view.install.SetText(d.text("Cập nhật ngay", "Update now"))
	view.install.SetVisible(view.state.Package != nil)
	view.install.SetEnabled(!view.installing)
	view.download.SetEnabled(!view.installing)
	view.changes.SetText(d.text("Xem thay đổi", "View changes"))
	view.download.SetText(d.text("Tải cập nhật", "Download update"))
	d.studio.refresh()
}

// updateMessage describes the version on offer and how far the update is.
func (d *desktop) updateMessage() string {
	view := &d.updateView
	switch {
	case view.installing && view.percent == 100:
		return fmt.Sprintf(d.text("Đang cập nhật lên %s. StatHop sẽ tự mở lại sau vài giây.",
			"Updating to %s. StatHop opens again in a few seconds."), view.state.LatestVersion)
	case view.installing:
		return fmt.Sprintf(d.text("Đang tải %s… %d%%", "Downloading %s… %d%%"), view.state.LatestVersion, view.percent)
	case view.problem != "":
		return view.problem
	case view.state.Package != nil:
		return fmt.Sprintf(d.text("Có phiên bản %s. StatHop sẽ tự mở lại sau khi cập nhật.",
			"Version %s is available. StatHop opens again after the update."), view.state.LatestVersion)
	}
	return fmt.Sprintf(d.text("Có phiên bản %s. Tải bản mới rồi thoát StatHop để thay bản cũ.",
		"Version %s is available. Download it, then quit StatHop to replace the old version."), view.state.LatestVersion)
}

func (d *desktop) openUpdateURL(address string) {
	if d.updateView.state.State != updates.Available || address == "" {
		return
	}
	err := windows.ShellExecute(windows.Handle(d.window.Handle()), windows.StringToUTF16Ptr("open"),
		windows.StringToUTF16Ptr(address), nil, nil, win.SW_SHOWNORMAL)
	if err != nil {
		walk.MsgBox(d.window, "StatHop", d.text("Không mở được trình duyệt. Hãy tải bản mới tại github.com/qthanhfc/StatHop/releases.",
			"Could not open your browser. Download the update at github.com/qthanhfc/StatHop/releases."), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}
