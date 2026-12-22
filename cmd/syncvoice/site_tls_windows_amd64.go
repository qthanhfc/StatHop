package main

import (
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"syncvoice/internal/receiver"
)

func (d *desktop) canChangePairingTransport(owner walk.Form) bool {
	if d.server == nil || !d.server.HasDevices() {
		return true
	}
	walk.MsgBox(owner, "StatHop", d.text("Ngắt điện thoại đã ghép trước khi đổi chế độ kết nối.", "Disconnect paired phones before changing the connection mode."), walk.MsgBoxIconInformation)
	return false
}

func (d *desktop) restartPairing(owner *walk.Dialog) {
	if owner != nil {
		owner.Accept()
	}
	d.closeServer()
	d.reloadNetworks()
	d.renderSettingsDetails()
}

func (d *desktop) configureSiteTLS(owner *walk.Dialog) {
	site, _ := receiver.ReadSiteTLS()
	var dialog *walk.Dialog
	var host, chain, key *walk.LineEdit
	var feedback *walk.TextLabel
	var save, cancel *walk.PushButton
	pick := func(field *walk.LineEdit, title string) {
		file := walk.FileDialog{Title: title, Filter: "PEM (*.pem;*.crt;*.key)|*.pem;*.crt;*.key|All files (*.*)|*.*"}
		ok, err := file.ShowOpen(dialog)
		if err != nil {
			setSettingsMessage(feedback, err.Error(), settingsErrorInk)
		} else if ok {
			field.SetText(file.FilePath)
			setSettingsMessage(feedback, "", desktopMuted)
		}
	}
	hostLabel := d.text("Tên miền của PC", "PC hostname")
	chainLabel := d.text("Chuỗi chứng chỉ PEM", "PEM certificate chain")
	keyLabel := d.text("Khóa riêng PEM trên PC", "PEM private key on this PC")
	settings := settingsDialog{
		window: &dialog, title: d.text("HTTPS theo tên miền", "Hostname-based HTTPS"),
		subtitle: d.text("Dùng tên miền và chứng chỉ mà trình duyệt điện thoại đã tin cậy.",
			"Use a hostname and a certificate that the phone’s browser already trusts."),
		width: 585, height: 505, save: &save, cancel: &cancel,
		initialFocus: func() { host.SetFocus() },
		body: []declarative.Widget{
			settingsCard(hostLabel,
				declarative.LineEdit{AssignTo: &host, Text: site.Host, CueBanner: "sync.example.com", Accessibility: declarative.Accessibility{Name: hostLabel}},
				settingsText(d.text("DNS trên Wi-Fi phải trỏ tên miền về địa chỉ LAN của PC, kể cả khi mất Internet.",
					"The Wi-Fi network must resolve the hostname to this PC’s LAN address, even when offline."), 9, desktopMuted, false),
			),
			settingsCard(d.text("Chứng chỉ và khóa riêng", "Certificate and private key"),
				settingsText(chainLabel, 10, desktopInk, true),
				settingsRow(
					declarative.LineEdit{AssignTo: &chain, Text: site.ChainPath, StretchFactor: 1, Accessibility: declarative.Accessibility{Name: chainLabel}},
					settingsButton(nil, d.text("Chọn chứng chỉ…", "Browse certificates…"), func() { pick(chain, chainLabel) }),
				),
				settingsText(keyLabel, 10, desktopInk, true),
				settingsRow(
					declarative.LineEdit{AssignTo: &key, Text: site.KeyPath, StretchFactor: 1, Accessibility: declarative.Accessibility{Name: keyLabel}},
					settingsButton(nil, d.text("Chọn khóa…", "Browse keys…"), func() { pick(key, keyLabel) }),
				),
				desktopText(&feedback, 9, settingsErrorInk, false),
			),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Hủy", "Cancel"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Kiểm tra và lưu", "Verify and save"), func() {
				if !d.canChangePairingTransport(dialog) {
					return
				}
				next := receiver.SiteTLS{
					Host:      strings.ToLower(strings.TrimSpace(host.Text())),
					ChainPath: strings.TrimSpace(chain.Text()), KeyPath: strings.TrimSpace(key.Text()),
				}
				if err := next.Save(); err != nil {
					setSettingsMessage(feedback, d.text("Không lưu được cấu hình HTTPS. ", "Could not save the HTTPS settings. ")+err.Error(), settingsErrorInk)
					return
				}
				d.useLocalCertificate = false
				dialog.Accept()
				d.restartPairing(owner)
			}),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop HTTPS", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	setSettingsVisible(feedback, false)
	dialog.Run()
}
