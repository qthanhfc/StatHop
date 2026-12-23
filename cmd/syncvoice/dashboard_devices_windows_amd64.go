package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/locale"
	"syncvoice/internal/receiver"
)

type desktopDeviceCard struct {
	device                      receiver.Device
	name, status, access        *walk.TextLabel
	rename, disconnect, options *walk.PushButton
}

var desktopDevicePermissions = [...]struct {
	flag receiver.Access
	name locale.Text
}{
	{receiver.UseInput, locale.Text{Vi: "Nhập liệu trên PC", En: "Type on the PC"}},
	{receiver.SendFiles, locale.Text{Vi: "Gửi tệp lên PC", En: "Send files to the PC"}},
	{receiver.ReceiveFiles, locale.Text{Vi: "Nhận tệp từ PC", En: "Receive files from the PC"}},
	{receiver.UsePointer, locale.Text{Vi: "Điều khiển chuột", En: "Control the pointer"}},
	{receiver.UseMedia, locale.Text{Vi: "Điều khiển Media", En: "Control media"}},
	{receiver.OpenApps, locale.Text{Vi: "Mở ứng dụng đã chọn", En: "Open selected apps"}},
	{receiver.ViewDashboard, locale.Text{Vi: "Xem Tổng quan", En: "View dashboard"}},
}

func (d *desktop) renderDeviceCards(devices []receiver.Device) {
	v := &d.dashboard
	v.deviceTitle.SetText(fmt.Sprintf(d.text("Điện thoại · %d", "Phones · %d"), len(devices)))
	rebuild := v.deviceServer != d.server || len(v.deviceCards) != len(devices)
	if !rebuild {
		for i, device := range devices {
			if v.deviceCards[i].device.ID != device.ID {
				rebuild = true
				break
			}
		}
	}
	if rebuild {
		v.deviceList.SetSuspended(true)
		for children := v.deviceList.Children(); children.Len() > 0; {
			children.At(children.Len() - 1).Dispose()
		}
		v.deviceCards = make([]desktopDeviceCard, len(devices))
		v.deviceServer = d.server
		for i, device := range devices {
			card := &v.deviceCards[i]
			card.device = device
			server := d.server
			widget := declarative.Composite{
				Background: declarative.SolidColorBrush{Color: desktopCanvas},
				Layout:     declarative.VBox{Margins: desktopMargins(9), Spacing: 5},
				Children: []declarative.Widget{
					desktopText(&card.name, 11, desktopInk, true),
					desktopText(&card.status, 9, desktopGreen, false),
					desktopText(&card.access, 9, desktopMuted, false),
					declarative.Composite{
						Layout: declarative.HBox{MarginsZero: true, Spacing: 4},
						Children: []declarative.Widget{
							declarative.PushButton{AssignTo: &card.rename, OnClicked: func() { d.renameDevice(server, card.device) }},
							declarative.PushButton{AssignTo: &card.disconnect, OnClicked: func() { d.disconnect(server, card.device.ID) }},
							declarative.PushButton{AssignTo: &card.options, OnClicked: func() { d.deviceSettings(server, card.device) }},
						},
					},
				},
			}
			if err := widget.Create(declarative.NewBuilder(v.deviceList)); err != nil {
				d.setStatus("Không hiển thị được điện thoại đã ghép.", "Could not show the paired phone.")
			}
		}
		v.deviceList.SetSuspended(false)
	}
	for i, device := range devices {
		card := &v.deviceCards[i]
		card.device = device
		if card.options == nil {
			continue
		}
		info, ok := d.server.DeviceConnection(device.ID)
		card.name.SetText(device.Name(d.english))
		status, statusColor := d.text("Chờ kết nối lại", "Waiting to reconnect"), desktopMuted
		if ok && info.Online {
			minutes := max(0, int((time.Until(info.Expires)+time.Minute-1)/time.Minute))
			if minutes >= 60 {
				status = fmt.Sprintf(d.text("● Đã kết nối · còn %d giờ %02d phút", "● Connected · %dh %02dm left"), minutes/60, minutes%60)
			} else {
				status = fmt.Sprintf(d.text("● Đã kết nối · còn %d phút", "● Connected · %d min left"), minutes)
			}
			statusColor = desktopGreen
		}
		card.status.SetTextColor(statusColor)
		card.status.SetText(status)
		badges := []string{}
		if info.Remembered {
			badges = append(badges, d.text("Đã ghi nhớ", "Remembered"))
		}
		if info.Access == receiver.FullAccess {
			badges = append(badges, d.text("Đủ quyền", "Full access"))
		} else if info.Access == receiver.FilesOnly {
			badges = append(badges, d.text("Chỉ gửi nhận tệp", "Files only"))
		} else if info.Access == 0 {
			badges = append(badges, d.text("Tạm khóa", "Paused"))
		} else {
			badges = append(badges, d.text("Quyền tùy chỉnh", "Custom access"))
		}
		card.access.SetText(strings.Join(badges, " · "))
		card.rename.SetText(d.text("Đổi tên", "Rename"))
		card.disconnect.SetText(d.text("Ngắt", "Disconnect"))
		card.options.SetText(d.text("Quyền…", "Access…"))
	}
}

func (d *desktop) deviceSettings(server *receiver.Server, device receiver.Device) {
	if d.server != server {
		return
	}
	info, ok := server.DeviceConnection(device.ID)
	if !ok {
		return
	}
	var dialog *walk.Dialog
	var cancel, save, forget *walk.PushButton
	var feedback *walk.TextLabel
	var boxes [len(desktopDevicePermissions)]*walk.CheckBox
	children := make([]declarative.Widget, 0, len(boxes)+2)
	for i, permission := range desktopDevicePermissions {
		children = append(children, declarative.CheckBox{
			AssignTo: &boxes[i], Text: permission.name.In(d.english), Checked: info.Access.Has(permission.flag),
		})
	}
	if info.Remembered {
		children = append(children, declarative.TextLabel{
			Text:      d.text("Quyền chuột, Media và mở ứng dụng được lưu.", "Mouse, Media and app launch permissions are saved."),
			TextColor: desktopMuted,
		})
	}
	children = append(children, desktopText(&feedback, 9, settingsErrorInk, false))
	settings := settingsDialog{
		window: &dialog, title: d.text("Quyền trong phiên", "Session permissions"), subtitle: device.Name(d.english),
		width: 490, height: 475, save: &save, cancel: &cancel,
		body: []declarative.Widget{settingsCard(d.text("Cho phép điện thoại", "Allow this phone to"), children...)},
		footer: []declarative.Widget{
			settingsButton(&forget, d.text("Quên thiết bị…", "Forget device…"), func() {
				if !d.confirmForgetPhone(dialog, device.Name(d.english)) {
					return
				}
				if d.server != server {
					dialog.Cancel()
					return
				}
				if err := server.ForgetDevice(device.ID); err != nil {
					setSettingsMessage(feedback, d.text("Chưa quên được thiết bị.", "Could not forget the phone."), settingsErrorInk)
					return
				}
				dialog.Accept()
				if !server.HasDevices() && d.qr == nil {
					d.reloadNetworks()
				}
				d.updateTray()
			}),
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Hủy", "Cancel"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Lưu", "Save"), func() {
				var rights receiver.Access
				for i, permission := range desktopDevicePermissions {
					if boxes[i].Checked() {
						rights |= permission.flag
					}
				}
				err := receiver.ErrDeviceNotFound
				if d.server == server {
					err = server.SaveDeviceAccess(device.ID, rights)
				}
				if errors.Is(err, receiver.ErrDeviceNotFound) {
					setSettingsMessage(feedback, d.text("Điện thoại này đã ngắt kết nối.", "This phone has disconnected."), settingsErrorInk)
					save.SetEnabled(false)
					forget.SetEnabled(false)
					return
				}
				if err != nil {
					setSettingsMessage(feedback, d.text("Không lưu được quyền điều khiển.", "Could not save control permissions."), settingsErrorInk)
					return
				}
				dialog.Accept()
				d.updateTray()
			}),
		},
	}
	if err := settings.create(d.window); err != nil {
		walk.MsgBox(d.window, "StatHop", err.Error(), walk.MsgBoxIconWarning)
		return
	}
	defer dialog.Dispose()
	forget.SetVisible(info.Remembered)
	feedback.SetVisible(false)
	dialog.Run()
}
