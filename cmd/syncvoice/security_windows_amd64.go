package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/receiver"
)

func (d *desktop) securitySettings() {
	var dialog *walk.Dialog
	var duration [len(desktopSessionLengths)]*walk.RadioButton
	var mode, endpoint, fingerprint, warning, feedback *walk.TextLabel
	var save, cancel, useLocal, useIP, certButton *walk.PushButton
	site, siteErr := receiver.ReadSiteTLS()
	refresh := func() {
		server := d.server
		origin := ""
		if server != nil {
			origin = server.Origin()
		}
		switch {
		case siteErr != nil:
			setSettingsMessage(mode, d.text("Cấu hình HTTPS cần được kiểm tra.", "The HTTPS configuration needs attention."), settingsErrorInk)
		case site.Enabled():
			setSettingsMessage(mode, d.text("HTTPS theo tên miền", "Hostname-based HTTPS")+" · "+site.Host, desktopInk)
		case d.useLocalCertificate:
			setSettingsMessage(mode, d.text("HTTPS với chứng chỉ riêng", "HTTPS with a private certificate"), desktopInk)
		default:
			setSettingsMessage(mode, d.text("QR nội bộ qua HTTP", "Local QR over HTTP"), desktopInk)
		}
		if origin == "" {
			origin = d.text("PC chưa mở kết nối LAN.", "The PC is not listening on the local network.")
		}
		endpoint.SetText(origin)
		setSettingsVisible(useLocal, site.Enabled() || siteErr != nil || d.useLocalCertificate)
		lanMode := !site.Enabled() && siteErr == nil && !d.useLocalCertificate && d.remembered != nil
		setSettingsVisible(useIP, lanMode)
		if lanMode {
			_, withIP := d.remembered.Endpoint()
			if withIP {
				useIP.SetText(d.text("Dùng tên .local", "Use the .local name"))
			} else {
				useIP.SetText(d.text("Dùng địa chỉ IP", "Use an IP address"))
			}
		}
		var certificate []byte
		if server != nil {
			certificate = server.TrustCertificate()
		}
		if len(certificate) > 0 {
			hash := certificateFingerprint(certificate)
			fingerprint.SetText("SHA-256\n" + hash[:32] + "\n" + hash[32:])
			certButton.SetText(d.text("Xuất chứng chỉ riêng…", "Export private certificate…"))
		} else {
			certButton.SetText(d.text("Tạo chứng chỉ riêng…", "Create private certificate…"))
		}
		setSettingsVisible(fingerprint, len(certificate) > 0)
		certButton.SetEnabled(len(certificate) > 0 || (!site.Enabled() && siteErr == nil))
		setSettingsVisible(warning, server != nil && server.HasDevices())
	}

	durations := make([]declarative.Widget, 0, len(duration)+1)
	for i, value := range desktopSessionLengths {
		durations = append(durations, declarative.RadioButton{
			AssignTo: &duration[i], Text: fmt.Sprintf(d.text("%d giờ", "%d hr"), int(value.Hours())),
		})
	}
	durations = append(durations, declarative.HSpacer{})
	hashText := desktopText(&fingerprint, 9, desktopMuted, false)
	hashText.Font.Family = "Consolas"
	warningText := desktopText(&warning, 10, settingsWarningInk, true)
	warningText.Text = d.text("Ngắt các điện thoại đang ghép trước khi đổi chế độ kết nối.",
		"Disconnect paired phones before changing the connection mode.")
	settings := settingsDialog{
		window: &dialog, title: d.text("Cài đặt kết nối", "Connection settings"),
		subtitle: d.text("Chọn thời hạn phiên và địa chỉ mở từ mã QR.", "Choose the session duration and the address opened by the QR code."),
		width:    595, height: 640, save: &save, cancel: &cancel,
		body: []declarative.Widget{
			warningText,
			settingsCard(d.text("Thời hạn phiên cho mã QR mới", "Session duration for new QR codes"),
				settingsRow(durations...),
			),
			settingsCard(d.text("Địa chỉ và HTTPS", "Address and HTTPS"),
				desktopText(&mode, 11, desktopInk, true),
				desktopText(&endpoint, 10, desktopMuted, false),
				settingsRow(
					settingsButton(nil, d.text("Cấu hình HTTPS…", "Configure HTTPS…"), func() { d.configureSiteTLS(dialog) }),
					settingsButton(&useIP, d.text("Dùng địa chỉ IP", "Use an IP address"), func() {
						if d.remembered == nil || !d.canChangePairingTransport(dialog) {
							return
						}
						_, withIP := d.remembered.Endpoint()
						if err := d.remembered.SetUseIP(!withIP); err != nil {
							setSettingsMessage(feedback, d.text("Không lưu được địa chỉ QR.", "Could not save the QR address."), settingsErrorInk)
							return
						}
						d.restartPairing(dialog)
					}),
					settingsButton(&useLocal, d.text("Dùng QR nội bộ", "Use local network QR"), func() {
						if !d.canChangePairingTransport(dialog) {
							return
						}
						if site.Enabled() || siteErr != nil {
							disabled := site
							disabled.Disabled = true
							if err := disabled.Save(); err != nil {
								setSettingsMessage(feedback, d.text("Không lưu được chế độ QR nội bộ. ", "Could not save local QR mode. ")+err.Error(), settingsErrorInk)
								return
							}
						}
						d.useLocalCertificate = false
						d.restartPairing(dialog)
					}),
					declarative.HSpacer{},
				),
			),
			settingsCard(d.text("Chứng chỉ riêng", "Private certificate"),
				settingsText(d.text("Dùng chứng chỉ riêng cho các thiết bị cần tin cậy PC theo cách thủ công.",
					"Use a private certificate for devices that will trust this PC manually."), 9, desktopMuted, false),
				hashText,
				settingsRow(settingsButton(&certButton, "", func() {
					server := d.server
					if server != nil && len(server.TrustCertificate()) > 0 {
						d.exportTrust(dialog, server)
						return
					}
					if siteErr != nil || site.Enabled() || !d.canChangePairingTransport(dialog) {
						return
					}
					d.useLocalCertificate = true
					d.restartPairing(dialog)
					if d.server != nil && len(d.server.TrustCertificate()) > 0 {
						d.exportTrust(d.window, d.server)
					}
				}), declarative.HSpacer{}),
			),
			settingsCard("",
				settingsRow(settingsButton(nil, d.text("Điện thoại đã ghi nhớ…", "Remembered phones…"),
					func() { d.manageRememberedPhones(dialog) }), declarative.HSpacer{}),
				settingsRow(settingsButton(nil, d.text("Lưu trữ tệp nhận…", "Received file storage…"),
					func() { d.storageSettings(dialog) }), declarative.HSpacer{}),
				settingsRow(settingsButton(nil, d.text("Chặn quảng cáo…", "Block ads…"),
					func() { d.adBlockSettings(dialog) }), declarative.HSpacer{}),
			),
			desktopText(&feedback, 9, desktopMuted, false),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Áp dụng", "Apply"), func() {
				for i, radio := range duration {
					if radio.Checked() {
						dialog.Accept()
						if d.nextLifetime != desktopSessionLengths[i] {
							d.nextLifetime = desktopSessionLengths[i]
							d.reloadNetworks()
							d.savePreferences()
						}
						return
					}
				}
			}),
		},
	}
	if err := settings.create(d.window); err != nil {
		walk.MsgBox(d.window, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	for i, value := range desktopSessionLengths {
		duration[i].SetChecked(value == d.nextLifetime)
	}
	setSettingsVisible(feedback, false)
	refresh()
	defer d.watchSettingsDialog(dialog, refresh)()
	dialog.Run()
}

func certificateFingerprint(cert []byte) string {
	hash := sha256.Sum256(cert)
	return strings.ToUpper(hex.EncodeToString(hash[:]))
}

func (d *desktop) exportTrust(owner walk.Form, server *receiver.Server) {
	cert := server.TrustCertificate()
	if len(cert) == 0 {
		return
	}
	picker := walk.FileDialog{
		Title:    d.text("Lưu chứng chỉ công khai cho điện thoại", "Export public trust certificate"),
		FilePath: "StatHop-" + d.listenIP.String() + ".cer", Filter: "Certificate (*.cer)|*.cer", Flags: 2,
	}
	ok, err := picker.ShowSave(owner)
	if err == nil && !ok {
		return
	}
	if err == nil {
		err = os.WriteFile(picker.FilePath, cert, 0644)
	}
	if err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}

	hash := certificateFingerprint(cert)
	var dialog *walk.Dialog
	var closeButton *walk.PushButton
	var feedback *walk.TextLabel
	settings := settingsDialog{
		window: &dialog, title: d.text("Đã xuất chứng chỉ riêng", "Private certificate exported"),
		subtitle: d.text("Đối chiếu dấu vân tay trước khi thiết lập tin cậy trên điện thoại.",
			"Compare the fingerprint before trusting the certificate on your phone."),
		width: 535, height: 420, cancel: &closeButton,
		body: []declarative.Widget{
			settingsCard(d.text("Chứng chỉ công khai", "Public certificate"),
				settingsText(picker.FilePath, 10, desktopMuted, false),
				settingsText(d.text("Chuyển tệp .cer tới thiết bị đã chọn qua kênh tin cậy.",
					"Transfer the .cer file to the chosen device over a trusted channel."), 9, desktopMuted, false),
			),
			settingsCard("SHA-256",
				declarative.TextEdit{
					Text: hash[:32] + "\r\n" + hash[32:], ReadOnly: true, MinSize: declarative.Size{Height: 54},
					Font: declarative.Font{Family: "Consolas", PointSize: 11}, Accessibility: declarative.Accessibility{Name: "SHA-256"},
				},
				settingsRow(settingsButton(nil, d.text("Sao chép dấu vân tay", "Copy fingerprint"), func() {
					if err := walk.Clipboard().SetText(hash); err != nil {
						setSettingsMessage(feedback, d.text("Chưa sao chép được dấu vân tay.", "Could not copy the fingerprint."), settingsErrorInk)
						return
					}
					setSettingsMessage(feedback, d.text("Đã sao chép dấu vân tay.", "Fingerprint copied."), desktopGreen)
				}), declarative.HSpacer{}),
				desktopText(&feedback, 9, desktopMuted, false),
			),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{}, settingsButton(&closeButton, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop HTTPS", "SHA-256\n"+hash[:32]+"\n"+hash[32:], walk.MsgBoxIconInformation)
		return
	}
	defer dialog.Dispose()
	setSettingsVisible(feedback, false)
	dialog.Run()
}
