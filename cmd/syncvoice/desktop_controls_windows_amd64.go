package main

import (
	"slices"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/locale"
	"syncvoice/internal/receiver"
	"syncvoice/internal/translation"
)

func (d *desktop) text(vi, en string) string {
	return locale.Text{Vi: vi, En: en}.In(d.english)
}

func (d *desktop) setStatus(vi, en string) {
	d.statusText = locale.Text{Vi: vi, En: en}
	d.studio.refresh()
}

func (d *desktop) changeOutput() {
	index := d.outputChoice.CurrentIndex()
	if !d.updatingOutput && index >= 0 && index < len(d.outputCodes) {
		d.output.Select(d.outputCodes[index])
		d.savePreferences()
		d.refreshOutputChoices()
	}
}

func (d *desktop) refreshOutputChoices() {
	status := d.output.Status()
	d.outputCodes = []translation.Language{translation.Original}
	labels := []string{d.text("Giữ nguyên", "Original")}
	selectedMissing := false
	for _, option := range status.Options {
		d.outputCodes = append(d.outputCodes, option.Code)
		label := option.Label(d.english)
		if option.Unavailable {
			label += d.text(" · Chưa sẵn sàng", " · Unavailable")
			selectedMissing = true
		}
		labels = append(labels, label)
	}

	d.updatingOutput = true
	d.outputChoice.SetModel(labels)
	d.outputChoice.SetCurrentIndex(slices.Index(d.outputCodes, status.Selected))
	d.updatingOutput = false

	var hint string
	switch {
	case !status.Online:
		hint = d.text("Đang chờ LibreTranslate tại "+translation.LocalAddress+".",
			"Waiting for LibreTranslate at "+translation.LocalAddress+".")
	case selectedMissing:
		hint = d.text("Nạp lại mô hình cho ngôn ngữ đã chọn.", "Reload the model for the selected language.")
	case len(status.Options) == 0:
		hint = d.text("Nạp mô hình dịch trong LibreTranslate.", "Load translation models in LibreTranslate.")
	}
	d.outputHint.SetText(hint)
	d.outputHint.SetVisible(hint != "")
}

func (d *desktop) applyLanguage() {
	d.renderUpdate()
	d.renderDashboardLanguage()
	d.outputLabel.SetText(d.text("Ngôn ngữ đầu ra", "Output language"))
	d.refreshOutputChoices()
	d.studio.inboxAction.SetText(d.text("Hộp nhận & chia sẻ", "Inbox and sharing"))
	d.studio.settingsAction.SetText(d.text("Cài đặt", "Settings"))
	d.pairAction.SetText(d.text("Mở StatHop", "Open StatHop"))
	d.renameAction.SetText(d.text("Đổi tên điện thoại", "Rename phone"))
	d.stopAction.SetText(d.text("Ngắt kết nối", "Disconnect"))
	d.startMenuAction.SetText(d.text("Thêm vào menu Start", "Add to Start menu"))
	d.startupAction.SetText(d.text("Khởi động cùng Windows", "Start with Windows"))
	d.imageFolderAction.SetText(d.text("Chọn thư mục nhận tệp…", "Choose receiving folder…"))
	d.fileLocationAction.SetText(d.text("Mở vị trí tệp vừa nhận", "Show most recent file in Explorer"))
	d.mediaAppsAction.SetText(d.text("Ứng dụng trong tab Media…", "Apps in the Media tab…"))
	d.dnsFilterAction.SetText(d.text("Chặn quảng cáo…", "Block ads…"))
	d.rememberedAction.SetText(d.text("Điện thoại đã ghi nhớ…", "Remembered phones…"))
	d.updateImageFolderLabel()
	d.exitAction.SetText(d.text("Thoát", "Quit"))
	d.updateTray()
}

func (d *desktop) renameDevice(server *receiver.Server, device receiver.Device) {
	if d.server != server {
		return
	}
	title := d.text("Đổi tên điện thoại", "Rename phone")
	var dialog *walk.Dialog
	var name *walk.LineEdit
	var save, cancel *walk.PushButton
	var feedback *walk.TextLabel
	label := d.text("Tên điện thoại", "Phone name")
	settings := settingsDialog{
		window: &dialog, title: title, width: 460, height: 305, save: &save, cancel: &cancel,
		initialFocus: func() { name.SetFocus() },
		body: []declarative.Widget{
			settingsCard(label,
				declarative.LineEdit{
					AssignTo: &name, Text: device.Name(d.english), MaxLength: receiver.MaxDeviceNameUnits,
					Accessibility: declarative.Accessibility{Name: label},
				},
				desktopText(&feedback, 9, settingsErrorInk, false),
			),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Hủy", "Cancel"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Lưu", "Save"), func() {
				err := receiver.ErrDeviceNotFound
				if d.server == server {
					err = server.RenameDevice(device.ID, name.Text())
				}
				switch err {
				case nil:
					dialog.Accept()
					d.updateTray()
				case receiver.ErrInvalidDeviceName:
					setSettingsMessage(feedback, d.text("Nhập tên trên một dòng, tối đa 40 ký tự.", "Enter a name on one line, up to 40 characters."), settingsErrorInk)
				default:
					setSettingsMessage(feedback, d.text("Điện thoại này đã ngắt kết nối.", "This phone has disconnected."), settingsErrorInk)
					save.SetEnabled(false)
				}
			}),
		},
	}
	if err := settings.create(d.window); err != nil {
		walk.MsgBox(d.window, title, d.text("Không mở được hộp đổi tên.", "Could not open the rename dialog."), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	feedback.SetVisible(false)
	dialog.Run()
}
