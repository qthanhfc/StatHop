package main

import (
	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/imagestore"
)

func (d *desktop) storageSettings(owner walk.Form) {
	limits := d.images.Policy()
	var dialog *walk.Dialog
	var folder *walk.LineEdit
	var folderMessage, policyMessage *walk.TextLabel
	var reserve, quota *walk.NumberEdit
	var keep *walk.CheckBox
	var save, cancel, openFolder *walk.PushButton

	folderTitle := d.text("Thư mục nhận tệp", "Receiving folder")
	refreshFolder := func() {
		path := d.images.Folder().Path
		folder.SetText(path)
		folder.SetToolTipText(path)
		openFolder.SetEnabled(path != "")
	}
	reserveLabel := d.text("Dung lượng trống tối thiểu", "Minimum free space")
	quotaLabel := d.text("Hạn mức mỗi phiên điện thoại", "Allowance per phone session")
	settings := settingsDialog{
		window: &dialog, title: d.text("Lưu trữ", "Storage"),
		subtitle: d.text("Chọn nơi nhận tệp và dung lượng dành cho mỗi điện thoại.", "Set the receiving folder and the storage available to each phone."),
		width:    570, height: 510, save: &save, cancel: &cancel,
		body: []declarative.Widget{
			settingsCard(folderTitle,
				declarative.LineEdit{
					AssignTo: &folder, ReadOnly: true, Font: declarative.Font{Family: "Consolas", PointSize: 10},
					Accessibility: declarative.Accessibility{Name: folderTitle},
				},
				settingsRow(
					settingsButton(nil, d.text("Đổi thư mục…", "Change folder…"), func() {
						changed, err := d.selectReceivingFolder(dialog)
						if err != nil {
							setSettingsMessage(folderMessage, d.text("Không lưu được thư mục nhận tệp.", "Could not save the receiving folder."), settingsErrorInk)
						} else if changed {
							refreshFolder()
							setSettingsMessage(folderMessage, d.text("Đã đổi thư mục nhận.", "Receiving folder updated."), desktopGreen)
						}
					}),
					settingsButton(&openFolder, d.text("Mở", "Open"), func() {
						if err := d.openReceivingFolderFor(dialog); err != nil {
							setSettingsMessage(folderMessage, d.text("Chưa mở được thư mục nhận. Kiểm tra lại đường dẫn.", "Could not open the receiving folder. Check its path."), settingsErrorInk)
						}
					}),
					declarative.HSpacer{},
				),
				desktopText(&folderMessage, 9, desktopMuted, false),
			),
			settingsCard(d.text("Lưu trữ tệp nhận", "Incoming file limits"),
				settingsRow(
					settingsInlineText(nil, reserveLabel, 10, desktopInk, false),
					declarative.HSpacer{},
					declarative.NumberEdit{
						AssignTo: &reserve, MinValue: 16, MaxValue: 65536, Value: float64(limits.ReserveMiB),
						Suffix: " MiB", MinSize: declarative.Size{Width: 116}, Accessibility: declarative.Accessibility{Name: reserveLabel},
					},
				),
				settingsRow(
					settingsInlineText(nil, quotaLabel, 10, desktopInk, false),
					declarative.HSpacer{},
					declarative.NumberEdit{
						AssignTo: &quota, MinValue: 1, MaxValue: 1048576, Value: float64(limits.SessionMiB),
						Suffix: " MiB", MinSize: declarative.Size{Width: 116}, Accessibility: declarative.Accessibility{Name: quotaLabel},
					},
				),
				declarative.CheckBox{AssignTo: &keep, Checked: limits.KeepChatImages, Text: d.text("Giữ cả ảnh đã gắn vào chat", "Keep images pasted into chat")},
				settingsText(d.text("Khi chạm ngưỡng, điện thoại báo lỗi trên tệp đang gửi. Tệp đã lưu vẫn dùng được.",
					"When a limit is reached, the phone reports it on the current transfer. Previously saved files stay available."), 9, desktopMuted, false),
				desktopText(&policyMessage, 9, settingsErrorInk, false),
			),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Lưu hạn mức", "Save limits"), func() {
				next := imagestore.Policy{ReserveMiB: int64(reserve.Value()), SessionMiB: int64(quota.Value()), KeepChatImages: keep.Checked()}
				if err := d.images.SetPolicy(next); err != nil {
					setSettingsMessage(policyMessage, d.text("Không lưu được hạn mức. Kiểm tra lại các giá trị và thử lại.", "Could not save the limits. Check the values and retry."), settingsErrorInk)
					return
				}
				dialog.Accept()
			}),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	refreshFolder()
	folderMessage.SetVisible(false)
	policyMessage.SetVisible(false)
	dialog.Run()
}
