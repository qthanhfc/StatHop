package main

import (
	"context"
	"fmt"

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
							declarative.PushButton{AssignTo: &d.updateView.changes, OnClicked: func() { d.openUpdateURL(d.updateView.state.ReleaseURL) }},
							declarative.PushButton{AssignTo: &d.updateView.download, OnClicked: func() { d.openUpdateURL(d.updateView.state.DownloadURL) }},
						},
					},
				},
			},
		},
	}
}

func (d *desktop) checkForUpdates(ctx context.Context) {
	d.tray.MessageClicked().Attach(func() {
		d.openStudioPage("settings")
	})
	beta := d.options.Beta
	go func() {
		state := updates.Check(ctx, beta)
		if ctx.Err() != nil {
			return
		}
		d.onUI(func() {
			d.updateView.state = state
			d.logger().Info("update check", "state", state.State)
			d.renderUpdate()
			if state.State == updates.Available {
				// The banner remains available if Windows suppresses the balloon.
				d.tray.ShowInfo("StatHop", fmt.Sprintf(d.text(
					"Đã có StatHop %s. Mở StatHop để xem thay đổi hoặc tải cập nhật.",
					"StatHop %s is available. Open StatHop to view changes or download the update."), state.LatestVersion))
			}
		})
	}()
}

func (d *desktop) checkUpdatesNow() {
	s, o := &d.studio, &d.dashboard.overview
	if s.checking || o.ctx == nil || d.updateView.state.State == updates.Checking {
		return
	}
	s.checking = true
	beta := d.options.Beta
	go func() {
		status := updates.Check(o.ctx, beta)
		d.onUI(func() {
			s.checking = false
			d.updateView.state = status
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
		status = version + d.text(" · Chưa kiểm tra được bản mới. Sẽ thử lại khi mở ứng dụng.",
			" · Could not check for updates. Will retry next launch.")
	case updates.Development:
		status = d.text("StatHop · Bản phát triển", "StatHop · Development build")
	case updates.Available:
		status = d.text("Đang dùng ", "Running ") + version + "."
	}
	view.status.SetText(status)
	view.panel.SetVisible(view.state.State == updates.Available)
	view.message.SetText(fmt.Sprintf(d.text("Đã có StatHop %s. Tải bản mới rồi thoát ứng dụng để thay bản cũ.",
		"StatHop %s is available. Download it, then quit the app to replace the old version."), view.state.LatestVersion))
	view.changes.SetText(d.text("Xem thay đổi", "View changes"))
	view.download.SetText(d.text("Tải cập nhật", "Download update"))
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
