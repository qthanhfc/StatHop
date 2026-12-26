package main

import (
	"fmt"
	"slices"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/receiver"
)

type rememberedPhoneRows struct {
	walk.TableModelBase
	phones  []receiver.RememberedPhone
	english bool
}

func (m *rememberedPhoneRows) RowCount() int { return len(m.phones) }

func (m *rememberedPhoneRows) Value(row, column int) any {
	phone := m.phones[row]
	if column == 0 {
		return phone.Name(m.english)
	}
	if phone.RememberedAt.IsZero() {
		return "—"
	}
	format := "02/01/2006"
	if m.english {
		format = "02 Jan 2006"
	}
	return phone.RememberedAt.Local().Format(format)
}

func (d *desktop) manageRememberedPhones(owner walk.Form) {
	if d.remembered == nil {
		message := d.text("Không đọc được danh sách điện thoại đã ghi nhớ.", "Could not read the remembered phones.")
		walk.MsgBox(owner, "StatHop", message+"\n"+fmt.Sprint(d.rememberedError), walk.MsgBoxIconWarning)
		return
	}
	model := &rememberedPhoneRows{english: d.english, phones: d.remembered.Phones()}
	var dialog *walk.Dialog
	var phones *walk.TableView
	var forget, mode, closeButton *walk.PushButton
	var modeText, address, empty, result, addressError *walk.TextLabel
	selectionChanged := func() {
		if phones != nil && forget != nil {
			index := phones.CurrentIndex()
			forget.SetEnabled(index >= 0 && index < len(model.phones))
		}
	}
	refresh := func() {
		current := d.remembered.Phones()
		if !slices.Equal(model.phones, current) {
			index := phones.CurrentIndex()
			var key string
			if index >= 0 && index < len(model.phones) {
				key = model.phones[index].Key
			}
			model.phones = current
			model.PublishRowsReset()
			if len(current) > 0 {
				previous := slices.IndexFunc(current, func(phone receiver.RememberedPhone) bool { return phone.Key == key })
				if previous < 0 {
					previous = max(0, min(index, len(current)-1))
				}
				phones.SetCurrentIndex(previous)
			}
			d.renderSettingsDetails()
		}
		setSettingsVisible(phones, len(current) > 0)
		setSettingsVisible(empty, len(current) == 0)
		selectionChanged()
		host, useIP := d.remembered.Endpoint()
		if useIP {
			modeText.SetText(d.text("Địa chỉ IP · dấu trang phụ thuộc vào IP hiện tại của PC.",
				"IP address · bookmarks depend on this PC’s current IP."))
			mode.SetText(d.text("Dùng tên .local", "Use the .local name"))
		} else {
			modeText.SetText(d.text("Tên máy · ", "Computer name · ") + host +
				d.text(" · điện thoại không đọc được tên này sẽ dùng địa chỉ IP.", " · phones that cannot look up this name use the IP address."))
			mode.SetText(d.text("Dùng địa chỉ IP", "Use an IP address"))
		}
		origin := d.text("PC chưa mở kết nối LAN.", "The PC is not listening on the local network.")
		if d.server != nil {
			origin = d.text("Địa chỉ đang dùng · ", "Current address · ") + d.server.Origin()
		}
		address.SetText(origin)
	}
	forgetSelected := func() {
		index := phones.CurrentIndex()
		if index < 0 || index >= len(model.phones) {
			return
		}
		phone := model.phones[index]
		if !d.confirmForgetPhone(dialog, phone.Name(d.english)) {
			return
		}
		var err error
		if d.server != nil {
			err = d.server.ForgetPhone(phone.Key)
		} else {
			err = d.remembered.Forget(phone.Key)
		}
		if err != nil {
			refresh()
			setSettingsMessage(result, d.text("Chưa quên được thiết bị. Hãy kiểm tra danh sách rồi thử lại.",
				"Could not forget the phone. Check the list and try again."), settingsErrorInk)
			return
		}
		refresh()
		setSettingsMessage(result, d.text("Đã quên ", "Forgot ")+phone.Name(d.english), desktopGreen)
		d.updateTray()
		if d.window.Visible() && d.server != nil && !d.server.HasDevices() && d.qr == nil {
			d.showQR()
		}
	}
	settings := settingsDialog{
		window: &dialog, title: d.text("Điện thoại đã ghi nhớ", "Remembered phones"),
		subtitle: d.text("Các điện thoại trong danh sách có thể kết nối lại từ dấu trang khi dùng chung mạng với PC.",
			"Phones in this list can reconnect from a bookmark when they share the PC’s network."),
		width: 575, height: 565, cancel: &closeButton,
		body: []declarative.Widget{
			settingsCard(d.text("Thiết bị", "Devices"),
				desktopText(&empty, 10, desktopMuted, false),
				declarative.TableView{
					AssignTo: &phones, Name: "rememberedPhones", Model: model, AlternatingRowBG: true,
					LastColumnStretched: true, NotSortableByHeaderClick: true,
					MinSize: declarative.Size{Height: 126}, CustomRowHeight: 24, OnCurrentIndexChanged: selectionChanged,
					Columns: []declarative.TableViewColumn{
						{Title: d.text("Điện thoại", "Phone"), Width: 240},
						{Title: d.text("Ngày ghi nhớ", "Remembered on"), Width: 128},
					},
				},
				settingsRow(settingsButton(&forget, d.text("Quên thiết bị…", "Forget device…"), forgetSelected), declarative.HSpacer{}),
				desktopText(&result, 9, desktopMuted, false),
			),
			settingsCard(d.text("Địa chỉ cho QR nội bộ", "Local QR address"),
				desktopText(&modeText, 10, desktopInk, true),
				desktopText(&address, 9, desktopMuted, false),
				settingsRow(settingsButton(&mode, "", func() {
					if !d.canChangePairingTransport(dialog) {
						return
					}
					_, useIP := d.remembered.Endpoint()
					if err := d.remembered.SetUseIP(!useIP); err != nil {
						setSettingsMessage(addressError, d.text("Không lưu được địa chỉ QR. Hãy thử lại.", "Could not save the QR address. Try again."), settingsErrorInk)
						return
					}
					d.restartPairing(dialog)
				}), declarative.HSpacer{}),
				desktopText(&addressError, 9, settingsErrorInk, false),
			),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&closeButton, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	defer d.watchSettingsDialog(dialog, refresh)()
	if model.RowCount() > 0 {
		phones.SetCurrentIndex(0)
	}
	result.SetVisible(false)
	addressError.SetVisible(false)
	refresh()
	dialog.Run()
}

func (d *desktop) confirmForgetPhone(owner walk.Form, phoneName string) bool {
	return d.confirmRemoval(owner, d.text("Quên thiết bị?", "Forget this phone?"), phoneName,
		d.text("Điện thoại sẽ cần quét mã QR mới để kết nối lại.", "This phone will need to scan a new QR code to reconnect."),
		d.text("Quên thiết bị", "Forget device"))
}

func (d *desktop) confirmRevokeAll() bool {
	return d.confirmRemoval(d.window, d.text("Thu hồi mọi thiết bị?", "Revoke all devices?"),
		d.text("Mọi điện thoại đang kết nối và đã ghi nhớ", "Every connected and remembered phone"),
		d.text("Các điện thoại bị ngắt ngay và phải quét mã QR mới. Tên và bố cục riêng của từng điện thoại cũng bị xóa.",
			"Phones disconnect now and must scan a new QR code. Their names and individual layouts are also removed."),
		d.text("Thu hồi tất cả", "Revoke all"))
}

func (d *desktop) confirmRemoval(owner walk.Form, title, subject, notice, accept string) bool {
	var dialog *walk.Dialog
	var cancel *walk.PushButton
	settings := settingsDialog{
		window: &dialog, title: title,
		subtitle: subject, width: 460, height: 300, save: &cancel, cancel: &cancel,
		body: []declarative.Widget{
			settingsNotice(notice),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Hủy", "Cancel"), func() { dialog.Cancel() }),
			settingsButton(nil, accept, func() { dialog.Accept() }),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return false
	}
	defer dialog.Dispose()
	accepted := dialog.Run() == walk.DlgCmdOK
	_ = owner.AsFormBase().Activate()
	return accepted
}
