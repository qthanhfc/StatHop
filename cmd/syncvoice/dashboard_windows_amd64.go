package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/locale"
	"syncvoice/internal/receiver"
)

var (
	desktopInk    = walk.RGB(31, 41, 51)
	desktopMuted  = walk.RGB(82, 96, 109)
	desktopCanvas = walk.RGB(245, 246, 247)
	desktopWhite  = walk.RGB(255, 255, 255)
	desktopBlue   = walk.RGB(45, 108, 181)
	desktopGreen  = walk.RGB(29, 122, 70)
)

var desktopSessionLengths = [...]time.Duration{time.Hour, receiver.SessionLifetime, 24 * time.Hour}

type windowsDashboard struct {
	overview                            desktopOverview
	pair, workspace, settings           *walk.Composite
	backing                             *walk.Composite
	qrExpired, noNetwork                bool
	pairTitle, pairHelp, qrPlaceholder  *walk.TextLabel
	qrCode                              *walk.Composite
	scanSteps                           [3]*walk.TextLabel
	qrClock, qrHint                     *walk.TextLabel
	qrProgress                          *walk.ProgressBar
	sessionLabel, addressLabel, address *walk.TextLabel
	session                             [len(desktopSessionLengths)]*walk.RadioButton
	addressMode                         *walk.PushButton
	deviceTitle, networkSummary         *walk.TextLabel
	deviceList                          *walk.Composite
	deviceCards                         []desktopDeviceCard
	deviceServer                        *receiver.Server
	addPhone                            *walk.PushButton
	folder, filesTitle                  *walk.TextLabel
	openFolder                          *walk.PushButton
	section                             *walk.ListBox
	pages                               [len(desktopSettingSections)]*walk.Composite
	settingsLabels                      []desktopLocalizedLabel
	settingsAddress, settingsPhones     *walk.TextLabel
	settingsFolder, settingsMedia       *walk.TextLabel
}

type desktopLocalizedLabel struct {
	text locale.Text
	set  func(string) error
}

func desktopMargins(pixels int) declarative.Margins {
	return declarative.Margins{Left: pixels, Top: pixels, Right: pixels, Bottom: pixels}
}

func desktopText(assign **walk.TextLabel, size int, color walk.Color, bold bool) declarative.TextLabel {
	return declarative.TextLabel{
		AssignTo: assign, MinSize: declarative.Size{Width: 1}, NoPrefix: true,
		Font: declarative.Font{Family: "Segoe UI", PointSize: size, Bold: bold}, TextColor: color,
	}
}

func (d *desktop) dashboardWidgets() []declarative.Widget {
	studio := &d.studio
	canvas := declarative.SolidColorBrush{Color: walk.RGB(7, 9, 12)}
	return []declarative.Widget{
		declarative.Composite{
			AssignTo: &studio.host, Visible: false, StretchFactor: 1, Background: canvas,
			Layout: declarative.VBox{MarginsZero: true},
		},
		declarative.Composite{
			AssignTo: &studio.placeholder, StretchFactor: 1, Background: canvas,
			Layout: declarative.VBox{Margins: desktopMargins(24)},
			Children: []declarative.Widget{
				declarative.VSpacer{},
				declarative.TextLabel{
					AssignTo: &studio.notice, Text: d.text("Đang mở StatHop…", "Opening StatHop…"),
					TextAlignment: declarative.AlignHCenterVCenter, TextColor: desktopWhite,
				},
				declarative.VSpacer{},
			},
		},
		// Pairing and device actions still use these controls to store and apply
		// selections. Keep them out of the visible window and its tab order.
		declarative.Composite{
			AssignTo: &d.dashboard.backing, Visible: false,
			Layout:   declarative.VBox{MarginsZero: true},
			Children: []declarative.Widget{d.dashboardPair(), d.dashboardWorkspace(), d.dashboardSettings(), d.overviewWidgets()},
		},
	}
}

func (d *desktop) dashboardPair() declarative.Widget {
	v := &d.dashboard
	title := desktopText(&v.pairTitle, 21, desktopInk, true)
	clock := desktopText(&v.qrClock, 10, desktopInk, true)
	clock.TextAlignment = declarative.AlignHCenterVCenter
	hint := desktopText(&v.qrHint, 9, desktopMuted, false)
	hint.TextAlignment = declarative.AlignHCenterVCenter
	placeholder := desktopText(&v.qrPlaceholder, 12, desktopMuted, true)
	placeholder.TextAlignment = declarative.AlignHCenterVCenter
	placeholder.MinSize.Height = 140

	var steps, sessions []declarative.Widget
	for i := range v.scanSteps {
		steps = append(steps, desktopText(&v.scanSteps[i], 11, desktopInk, false))
	}
	for i, duration := range desktopSessionLengths {
		sessions = append(sessions, declarative.RadioButton{AssignTo: &v.session[i], OnClicked: func() {
			if d.nextLifetime == duration {
				return
			}
			d.nextLifetime = duration
			d.savePreferences()
			if d.qr != nil {
				d.showQR()
			}
		}})
	}
	return declarative.Composite{
		AssignTo: &v.pair,
		Layout:   declarative.HBox{Margins: desktopMargins(16), Spacing: 14, Alignment: declarative.AlignHNearVNear},
		Children: []declarative.Widget{
			declarative.Composite{
				MinSize:    declarative.Size{Width: 292},
				Background: declarative.SolidColorBrush{Color: desktopWhite},
				Layout:     declarative.VBox{Margins: desktopMargins(18), Spacing: 8},
				Children: []declarative.Widget{
					declarative.VSpacer{},
					declarative.Composite{
						AssignTo: &v.qrCode, Layout: declarative.VBox{MarginsZero: true, Spacing: 7},
						Children: []declarative.Widget{
							declarative.ImageView{
								AssignTo: &d.qrView, Mode: declarative.ImageViewModeZoom,
								MinSize: declarative.Size{Width: 248, Height: 248}, MaxSize: declarative.Size{Width: 280, Height: 280},
								Alignment: declarative.AlignHCenterVCenter,
							},
							clock,
							declarative.ProgressBar{
								AssignTo: &v.qrProgress, MaxValue: int(receiver.PairingLifetime.Seconds()),
								MinSize: declarative.Size{Height: 7}, MaxSize: declarative.Size{Height: 7},
							},
							hint,
						},
					},
					placeholder,
					declarative.PushButton{AssignTo: &d.newCodeButton, OnClicked: d.reloadNetworks, MinSize: declarative.Size{Height: 34}},
					declarative.VSpacer{},
				},
			},
			declarative.Composite{
				StretchFactor: 2,
				Layout:        declarative.VBox{Margins: desktopMargins(10), Spacing: 14},
				Children: []declarative.Widget{
					title,
					desktopText(&v.pairHelp, 10, desktopMuted, false),
					declarative.Composite{Layout: declarative.VBox{MarginsZero: true, Spacing: 10}, Children: steps},
					declarative.Composite{
						Background: declarative.SolidColorBrush{Color: desktopWhite},
						Layout:     declarative.VBox{Margins: desktopMargins(12), Spacing: 5},
						Children: []declarative.Widget{
							declarative.Label{AssignTo: &d.networkLabel, TextColor: desktopMuted},
							declarative.ComboBox{AssignTo: &d.networkChoice, OnCurrentIndexChanged: func() {
								if !d.refreshing {
									d.showQR()
								}
							}},
							desktopText(&v.sessionLabel, 9, desktopMuted, false),
							declarative.Composite{Layout: declarative.HBox{MarginsZero: true, Spacing: 10}, Children: append(sessions, declarative.HSpacer{})},
							desktopText(&v.addressLabel, 9, desktopMuted, false),
							desktopText(&v.address, 10, desktopInk, true),
							declarative.PushButton{AssignTo: &v.addressMode, OnClicked: d.switchPairingAddress, MinSize: declarative.Size{Height: 30}},
						},
					},
					declarative.VSpacer{},
				},
			},
		},
	}
}

func (d *desktop) dashboardWorkspace() declarative.Widget {
	v := &d.dashboard
	return declarative.Composite{
		AssignTo: &v.workspace,
		Layout:   declarative.HBox{Margins: desktopMargins(16), Spacing: 14, Alignment: declarative.AlignHNearVNear},
		Children: []declarative.Widget{
			declarative.Composite{
				Background: declarative.SolidColorBrush{Color: desktopWhite},
				MinSize:    declarative.Size{Width: 236},
				Layout:     declarative.VBox{Margins: desktopMargins(12), Spacing: 9},
				Children: []declarative.Widget{
					desktopText(&v.deviceTitle, 10, desktopMuted, true),
					declarative.Composite{AssignTo: &v.deviceList, Layout: declarative.VBox{MarginsZero: true, Spacing: 7}},
					declarative.PushButton{AssignTo: &v.addPhone, MinSize: declarative.Size{Height: 33}, OnClicked: func() {
						d.reloadNetworks()
					}},
					declarative.VSpacer{},
					desktopText(&v.networkSummary, 9, desktopMuted, false),
				},
			},
			declarative.Composite{
				StretchFactor: 3,
				Layout:        declarative.VBox{Margins: desktopMargins(2), Spacing: 10},
				Children: []declarative.Widget{
					desktopText(&v.filesTitle, 17, desktopInk, true),
					declarative.Composite{
						Layout: declarative.HBox{MarginsZero: true, Spacing: 8},
						Children: []declarative.Widget{
							desktopText(&v.folder, 9, desktopMuted, false),
							declarative.PushButton{AssignTo: &v.openFolder, OnClicked: d.openReceivingFolder},
						},
					},
					d.transferWidgets(),
					d.transferHistoryWidgets(),
				},
			},
		},
	}
}

func (d *desktop) renderDashboard() {
	d.studio.refresh()
}

func (d *desktop) renderDashboardLanguage() {
	v := &d.dashboard
	v.pairTitle.SetText(d.text("Ghép điện thoại", "Pair a phone"))
	v.pairHelp.SetText(d.text("Điện thoại và PC cần cùng mạng nội bộ.", "Connect your phone and PC to the same local network."))
	v.scanSteps[0].SetText(d.text("1    Mở Camera trên điện thoại.", "1    Open the camera on your phone."))
	v.scanSteps[1].SetText(d.text("2    Hướng camera vào mã QR.", "2    Point the camera at the QR code."))
	v.scanSteps[2].SetText(d.text("3    Chạm liên kết để mở StatHop trong trình duyệt.", "3    Tap the link to open StatHop in a browser."))
	d.networkLabel.SetText(d.text("Mạng", "Network"))
	v.sessionLabel.SetText(d.text("Thời hạn phiên cho mã mới", "Session duration for new codes"))
	for i, duration := range desktopSessionLengths {
		v.session[i].SetText(fmt.Sprintf(d.text("%d giờ", "%d hr"), int(duration.Hours())))
	}
	v.addressLabel.SetText(d.text("Địa chỉ kết nối", "Connection address"))
	v.qrHint.SetText(d.text("Quét bằng camera. Mỗi mã dùng một lần.", "Scan with the camera. Each code works once."))
	v.addPhone.SetText(d.text("+ Ghép thêm điện thoại", "+ Pair another phone"))
	v.filesTitle.SetText(d.text("Ảnh và tài liệu", "Photos and documents"))
	v.openFolder.SetText(d.text("Mở thư mục", "Open folder"))
	d.renderSettingsLanguage()
	d.renderOverviewLanguage()
}

func (d *desktop) renderPairingDetails() {
	v := &d.dashboard
	for i, duration := range desktopSessionLengths {
		if d.nextLifetime == duration && !v.session[i].Checked() {
			v.session[i].SetChecked(true)
		}
	}
	active := d.qr != nil
	v.qrCode.SetVisible(active)
	v.qrPlaceholder.SetVisible(!active)
	if active {
		remaining := max(0, int((time.Until(d.expires)+time.Second-1)/time.Second))
		v.qrClock.SetText(fmt.Sprintf(d.text("Mã còn hiệu lực   %d:%02d", "Code expires in   %d:%02d"), remaining/60, remaining%60))
		v.qrProgress.SetValue(remaining)
	}
	switch {
	case len(d.networks) == 0:
		v.qrPlaceholder.SetText(d.text("Chưa có mạng nội bộ\nKết nối PC qua Wi-Fi hoặc cáp mạng.", "No local network\nConnect this PC over Wi-Fi or Ethernet."))
		d.newCodeButton.SetText(d.text("Kiểm tra lại", "Check again"))
	case v.qrExpired:
		v.qrPlaceholder.SetText(d.text("Mã QR đã hết hạn", "The QR code expired"))
		d.newCodeButton.SetText(d.text("Tạo mã mới", "Create new code"))
	default:
		v.qrPlaceholder.SetText(d.text("Tạo mã để ghép điện thoại", "Create a code to pair a phone"))
		d.newCodeButton.SetText(d.text("Tạo mã mới", "Create new code"))
	}
	address := ""
	if d.server != nil {
		address = d.server.Origin()
	}
	v.address.SetText(address)
	v.address.SetVisible(address != "")
	v.addressLabel.SetVisible(address != "")
	if d.remembered != nil {
		_, usesIP := d.remembered.Endpoint()
		if usesIP {
			v.addressMode.SetText(d.text("Dùng tên .local", "Use .local name"))
		} else {
			v.addressMode.SetText(d.text("Dùng địa chỉ IP", "Use IP address"))
		}
		v.addressMode.SetVisible(strings.HasPrefix(address, "http://"))
		v.addressMode.SetEnabled(d.server == nil || !d.server.HasDevices())
	} else {
		v.addressMode.SetVisible(false)
	}
	network := ""
	for _, candidate := range d.networks {
		if candidate.IP == d.listenIP {
			network = candidate.Name + " · " + candidate.IP.String()
			break
		}
	}
	v.networkSummary.SetText(network)
	v.networkSummary.SetVisible(network != "")
}

func (d *desktop) switchPairingAddress() {
	if d.remembered == nil || !d.canChangePairingTransport(d.window) {
		return
	}
	_, usesIP := d.remembered.Endpoint()
	if err := d.remembered.SetUseIP(!usesIP); err != nil {
		walk.MsgBox(d.window, "StatHop", err.Error(), walk.MsgBoxIconWarning)
		return
	}
	d.restartPairing(nil)
}

func (d *desktop) renderReceivingFolder() {
	folder := d.images.Folder()
	d.dashboard.folder.SetText(d.text("Thư mục nhận", "Receiving folder") + " · " + folder.Label())
	d.dashboard.openFolder.SetEnabled(folder.Path != "")
	d.dashboard.openFolder.SetToolTipText(folder.Path)
}

func (d *desktop) openReceivingFolder() {
	if err := d.openReceivingFolderFor(d.window); err != nil {
		d.setStatus("Chưa mở được thư mục nhận. Kiểm tra đường dẫn trong Cài đặt.", "Could not open the receiving folder. Check the path in Settings.")
	}
}

func (d *desktop) openReceivingFolderFor(owner walk.Form) error {
	folder := d.images.Folder()
	if err := folder.Prepare(); err != nil {
		return err
	}
	return windows.ShellExecute(windows.Handle(owner.Handle()), windows.StringToUTF16Ptr("open"),
		windows.StringToUTF16Ptr(folder.Path), nil, nil, win.SW_SHOWNORMAL)
}
