package main

import (
	"fmt"
	"slices"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/locale"
)

var desktopSettingSections = [...]locale.Text{
	{Vi: "Kết nối", En: "Connection"},
	{Vi: "Lưu trữ", En: "Storage"},
	{Vi: "Chung và cập nhật", En: "General and updates"},
	{Vi: "Ứng dụng Media", En: "Media apps"},
	{Vi: "Chặn quảng cáo", En: "Ad blocking"},
	{Vi: "Chia sẻ qua Wi-Fi", En: "Share over Wi-Fi"},
	{Vi: "Tiện ích YouTube", En: "YouTube extension"},
}

func (d *desktop) dashboardSettings() declarative.Widget {
	v := &d.dashboard
	label := func(words locale.Text, title bool) declarative.Widget {
		var widget *walk.TextLabel
		v.settingsLabels = append(v.settingsLabels, desktopLocalizedLabel{words, func(text string) error { return widget.SetText(text) }})
		if title {
			return desktopText(&widget, 17, desktopInk, true)
		}
		return desktopText(&widget, 10, desktopMuted, false)
	}
	button := func(widget **walk.PushButton, vi, en string, clicked func()) declarative.Widget {
		if widget == nil {
			var ptr *walk.PushButton
			widget = &ptr
		}
		v.settingsLabels = append(v.settingsLabels, desktopLocalizedLabel{locale.Text{Vi: vi, En: en}, func(text string) error { return (*widget).SetText(text) }})
		return declarative.Composite{
			Layout: declarative.HBox{MarginsZero: true, SpacingZero: true},
			Children: []declarative.Widget{
				declarative.PushButton{AssignTo: widget, MinSize: declarative.Size{Height: 34}, OnClicked: clicked},
				declarative.HSpacer{},
			},
		}
	}
	description := func(vi, en string) declarative.Widget { return label(locale.Text{Vi: vi, En: en}, false) }
	page := func(index int, items ...declarative.Widget) declarative.Widget {
		title := label(desktopSettingSections[index], true)
		return declarative.Composite{
			AssignTo:   &v.pages[index],
			Background: declarative.SolidColorBrush{Color: desktopWhite},
			Layout:     declarative.VBox{Margins: desktopMargins(16), Spacing: 10},
			Children:   slices.Concat([]declarative.Widget{title}, items, []declarative.Widget{declarative.VSpacer{}}),
		}
	}
	return declarative.Composite{
		AssignTo: &v.settings,
		Layout:   declarative.HBox{Margins: desktopMargins(16), Spacing: 14, Alignment: declarative.AlignHNearVNear},
		Children: []declarative.Widget{
			declarative.ListBox{
				AssignTo: &v.section, MinSize: declarative.Size{Width: 202, Height: 128},
				OnCurrentIndexChanged: d.showSettingsSection,
			},
			declarative.Composite{
				StretchFactor: 3,
				Layout:        declarative.VBox{MarginsZero: true, SpacingZero: true},
				Children: []declarative.Widget{
					page(0,
						desktopText(&v.settingsAddress, 10, desktopMuted, false),
						button(nil, "Thời hạn phiên và HTTPS…", "Session duration and HTTPS…", d.securitySettings),
						desktopText(&v.settingsPhones, 10, desktopMuted, false),
						button(nil, "Điện thoại đã ghi nhớ…", "Remembered phones…", func() { d.manageRememberedPhones(d.window) }),
					),
					page(1,
						desktopText(&v.settingsFolder, 10, desktopMuted, false),
						button(&d.imageFolderButton, "Chọn thư mục nhận tệp…", "Choose receiving folder…", d.chooseImageFolder),
						button(nil, "Thư mục và hạn mức…", "Folder and storage limits…", func() { d.storageSettings(d.window) }),
					),
					page(2,
						button(nil, "Thêm vào menu Start", "Add to Start menu", d.addToStartMenu),
						button(nil, "Khởi động cùng Windows…", "Start with Windows…", d.startupSettings),
						declarative.Label{AssignTo: &d.outputLabel},
						declarative.ComboBox{AssignTo: &d.outputChoice, OnCurrentIndexChanged: d.changeOutput},
						declarative.Label{AssignTo: &d.outputHint},
						d.updateWidgets(),
					),
					page(3,
						description("Chọn ứng dụng có thể mở từ tab Media trên điện thoại.",
							"Choose the apps you can open from your phone’s Media tab."),
						desktopText(&v.settingsMedia, 10, desktopMuted, false),
						button(nil, "Chọn ứng dụng…", "Choose apps…", d.chooseMediaApps),
					),
					page(4,
						description("Bật hoặc tạm dừng bộ lọc DNS, xem số truy vấn bị chặn và chỉnh danh sách cho phép.",
							"Turn on or pause the DNS filter, view blocked requests and edit the allowlist."),
						button(nil, "Mở bộ lọc DNS…", "Open DNS filter…", func() { d.adBlockSettings(d.window) }),
					),
					page(5,
						description("Chia sẻ bộ lọc DNS trên mạng Wi-Fi để điện thoại có thể dùng DNS của PC.",
							"Share the DNS filter over Wi-Fi so your phone can use the PC as its DNS server."),
						button(nil, "Cài đặt chia sẻ Wi-Fi…", "Wi-Fi sharing settings…", func() { d.wifiDNSSettings(d.window) }),
					),
					page(6,
						description("Mở thư mục tiện ích đi kèm, rồi tải tiện ích đã giải nén trong Chrome.",
							"Open the bundled extension folder, then load the unpacked extension in Chrome."),
						button(nil, "Hướng dẫn cài đặt…", "Setup guide…", func() { d.youtubeExtensionSettings(d.window) }),
					),
					declarative.HSpacer{},
				},
			},
		},
	}
}

func (d *desktop) renderSettingsLanguage() {
	v := &d.dashboard
	for _, label := range v.settingsLabels {
		_ = label.set(label.text.In(d.english))
	}
	active := max(0, v.section.CurrentIndex())
	var names []string
	for i, section := range desktopSettingSections {
		if i == 6 && !bundledYouTubeExtension() {
			break
		}
		names = append(names, section.In(d.english))
	}
	_ = v.section.SetModel(names)
	_ = v.section.SetCurrentIndex(min(active, len(names)-1))
	d.showSettingsSection()
	d.renderSettingsDetails()
}

func (d *desktop) renderSettingsDetails() {
	v := &d.dashboard
	if v.settingsAddress == nil {
		return
	}
	address := d.text("Chưa mở địa chỉ kết nối.", "The connection address is unavailable.")
	if d.server != nil {
		address = d.text("Địa chỉ đang dùng · ", "Current address · ") + d.server.Origin()
	}
	v.settingsAddress.SetText(address)
	phoneCount := 0
	if d.remembered != nil {
		phoneCount = len(d.remembered.Phones())
	}
	v.settingsPhones.SetText(fmt.Sprintf(d.text("Điện thoại đã ghi nhớ · %d", "Remembered phones · %d"), phoneCount))
	if d.images != nil {
		v.settingsFolder.SetText(d.text("Thư mục nhận tệp · ", "Receiving folder · ") + d.images.Folder().Path)
	}
	if d.mediaApps != nil {
		v.settingsMedia.SetText(fmt.Sprintf(d.text("Ứng dụng đã chọn · %d", "Selected apps · %d"), len(d.mediaApps.apps())))
	}
}

func (d *desktop) showSettingsSection() {
	v := &d.dashboard
	for i, page := range v.pages {
		if page != nil {
			page.SetVisible(i == max(0, v.section.CurrentIndex()))
		}
	}
}

func bundledYouTubeExtension() bool {
	_, err := youtubeExtensionFolder()
	return err == nil
}

func (d *desktop) startupSettings() {
	d.refreshStartupAction()
	title := d.text("Khởi động cùng Windows", "Start with Windows")
	question := d.text("Bật khởi động cùng Windows?", "Start StatHop with Windows?")
	if d.startupAction.Checked() {
		question = d.text("Tắt khởi động cùng Windows?", "Turn off starting StatHop with Windows?")
	}
	if walk.MsgBox(d.window, title, question, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
		d.toggleStartup()
	}
}
