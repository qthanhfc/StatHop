package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/adblock"
)

type desktopDNSFilter interface {
	State() adblock.WindowsState
	WiFiShareState() adblock.WiFiShareState
	Enable(uintptr) error
	Disable(uintptr) error
	TogglePause()
	Allowlist() string
	SaveAllowlist(string) error
	EnableWiFiShare(uintptr, netip.Addr) error
	DisableWiFiShare() error
}

func (d *desktop) adBlockSettings(owner walk.Form) {
	d.showAdBlockSettings(owner, d.dnsFilter)
}

func (d *desktop) showAdBlockSettings(owner walk.Form, filter desktopDNSFilter) {
	var dialog *walk.Dialog
	var panel *walk.Composite
	var status, detail, message *walk.TextLabel
	var total, counterLabel *walk.Label
	var enable, retry, pause, save, closeButton *walk.PushButton
	var allowlist *walk.TextEdit
	busy := false
	savedAllowlist := filter.Allowlist()
	normalizeLines := func(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }
	render := func() {
		state, wifi := filter.State(), filter.WiFiShareState()
		changing := busy || state.Changing
		headline := d.text("Đã tắt", "Off")
		note := d.text("Windows đang dùng DNS của mạng.", "Windows is using the network’s DNS settings.")
		action := d.text("Bật", "Turn on")
		color, background := desktopInk, desktopCanvas
		switch {
		case changing:
			headline = d.text("Đang cập nhật…", "Updating…")
			note = d.text("Đang áp dụng cài đặt DNS trên Windows.", "Applying DNS settings on Windows.")
		case state.NeedsReset:
			headline = d.text("Cần khôi phục DNS", "DNS restoration required")
			note = d.text("Khôi phục cấu hình DNS trước đó để tiếp tục.", "Restore the previous DNS settings to continue.")
			color, background = settingsErrorInk, settingsError
		case !state.Paused.IsZero():
			headline = d.text("Tạm dừng", "Paused")
			note = d.text("Tự tiếp tục lúc ", "Automatically resumes at ") + state.Paused.Local().Format("15:04")
			color, background = settingsWarningInk, settingsWarning
		case state.On:
			headline = d.text("Đang bật", "On")
			note = d.text("Truy vấn DNS trên PC đang qua bộ lọc StatHop.", "DNS queries on this PC are passing through StatHop.")
			color, background = desktopGreen, settingsSuccess
		case state.Automatic && (state.WaitingForNetwork || state.Problem == nil):
			headline = d.text("Đang chờ mạng", "Waiting for network")
			note = d.text("Bộ lọc sẽ tự bật khi kết nối sẵn sàng.", "The filter will start automatically when the network is ready.")
		case state.Automatic && errors.Is(state.Problem, windows.ERROR_CANCELLED):
			headline = d.text("Cần quyền Windows", "Windows permission required")
			note = d.text("Chọn Thử bật lại và cho phép Windows đổi DNS.", "Choose Retry and allow Windows to change DNS.")
			color, background = settingsWarningInk, settingsWarning
		case state.Automatic:
			headline = d.text("Chưa bật được", "Unable to start")
			note = d.text("Chọn Thử bật lại để áp dụng bộ lọc.", "Choose Retry to apply the filter.")
			color, background = settingsWarningInk, settingsWarning
		}
		if !changing && wifi.Address.IsValid() && !state.On {
			note += " " + d.text("Chia sẻ Wi-Fi đang hoạt động.", "Wi-Fi sharing is active.")
		}
		if state.NeedsReset {
			action = d.text("Khôi phục DNS", "Restore DNS")
		} else if state.Automatic || state.On {
			action = d.text("Tắt", "Turn off")
		}
		setSettingsPanelColor(panel, background)
		setSettingsMessage(status, headline, color)
		detail.SetText(note)
		countAvailable := state.On && !state.NeedsReset && !changing
		total.SetText(fmt.Sprint(state.BlockedQueries))
		setSettingsVisible(total, countAvailable)
		setSettingsVisible(counterLabel, countAvailable)
		closeButton.SetEnabled(!busy)
		enable.SetText(action)
		enable.SetEnabled(!changing)
		retry.SetEnabled(!changing)
		setSettingsVisible(retry, state.Automatic && !state.On && state.Problem != nil && !state.WaitingForNetwork)
		pause.SetEnabled(!changing && ((state.On && !state.NeedsReset) || wifi.Address.IsValid()))
		pauseText := d.text("Tạm dừng 15 phút", "Pause for 15 minutes")
		if !state.Paused.IsZero() || !wifi.Paused.IsZero() {
			pauseText = d.text("Tiếp tục chặn", "Resume blocking")
		}
		pause.SetText(pauseText)
		save.SetEnabled(!changing && normalizeLines(allowlist.Text()) != normalizeLines(savedAllowlist))
	}
	run := func(action func(uintptr) error) {
		if busy || filter.State().Changing {
			return
		}
		busy = true
		setSettingsMessage(message, "", desktopMuted)
		render()
		handle := uintptr(dialog.Handle())
		go func() {
			err := action(handle)
			d.onUI(func() {
				if dialog.IsDisposed() {
					return
				}
				busy = false
				render()
				if err != nil && !errors.Is(err, windows.ERROR_CANCELLED) {
					setSettingsMessage(message, d.text("Không cập nhật được DNS của Windows. ", "Could not update Windows DNS. ")+err.Error(), settingsErrorInk)
				}
			})
		}()
	}
	allowlistLabel := d.text("Danh sách cho phép", "Allowlist")
	countCaption := d.text("Truy vấn quảng cáo bị chặn trong phiên", "Ad queries blocked this session")
	advanced := []declarative.Widget{
		settingsRow(settingsButton(nil, d.text("Chia sẻ bộ lọc qua Wi-Fi…", "Share filter over Wi-Fi…"),
			func() { d.showWiFiDNSSettings(dialog, filter) }), declarative.HSpacer{}),
	}
	if bundledYouTubeExtension() {
		advanced = append(advanced, settingsRow(
			settingsButton(nil, d.text("Tiện ích YouTube cho Chrome…", "YouTube extension for Chrome…"),
				func() { d.youtubeExtensionSettings(dialog) }),
			declarative.HSpacer{},
		))
	}
	settings := settingsDialog{
		window: &dialog, title: d.text("Chặn quảng cáo", "Ad blocking"),
		subtitle: d.text("Quản lý bộ lọc DNS trên PC và danh sách tên miền được phép.", "Manage the PC’s DNS filter and allowed domains."),
		width:    620, height: 655, save: &save, cancel: &closeButton,
		body: []declarative.Widget{
			settingsStatusPanel(&panel, desktopCanvas,
				desktopText(&status, 13, desktopInk, true),
				desktopText(&detail, 10, desktopMuted, false),
				settingsRow(
					settingsInlineText(&total, "", 19, desktopInk, true),
					settingsInlineText(&counterLabel, countCaption, 9, desktopMuted, false),
					declarative.HSpacer{},
				),
			),
			settingsRow(
				settingsButton(&pause, d.text("Tạm dừng 15 phút", "Pause for 15 minutes"), func() { filter.TogglePause(); render() }),
				settingsButton(&enable, d.text("Bật", "Turn on"), func() {
					state := filter.State()
					if state.Automatic || state.On {
						run(filter.Disable)
					} else {
						run(filter.Enable)
					}
				}),
				settingsButton(&retry, d.text("Thử bật lại", "Retry"), func() { run(filter.Enable) }),
				declarative.HSpacer{},
			),
			settingsText(d.text("Tắt bộ lọc sẽ khôi phục cấu hình DNS trước đó của PC.", "Turning off the filter restores the PC’s previous DNS settings."), 9, desktopMuted, false),
			settingsCard(allowlistLabel,
				declarative.TextEdit{
					AssignTo: &allowlist, Name: "dnsAllowlist", Text: savedAllowlist, VScroll: true,
					Font:      declarative.Font{Family: "Consolas", PointSize: 10},
					MaxLength: adblock.MaxAllowlistBytes, MinSize: declarative.Size{Height: 90},
					Accessibility: declarative.Accessibility{Name: allowlistLabel},
					OnTextChanged: func() {
						if save != nil {
							setSettingsMessage(message, "", desktopMuted)
							render()
						}
					},
				},
				settingsText(d.text("Một tên miền mỗi dòng. Quảng cáo dùng chung tên miền với nội dung có thể vẫn xuất hiện.",
					"Enter one domain per line. Ads that share a domain with content may still appear."), 9, desktopMuted, false),
			),
			settingsCard(d.text("Nâng cao", "Advanced"), advanced...),
			desktopText(&message, 10, desktopMuted, false),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&closeButton, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Lưu danh sách", "Save allowlist"), func() {
				if err := filter.SaveAllowlist(allowlist.Text()); err != nil {
					setSettingsMessage(message, d.text("Không lưu được danh sách cho phép. ", "Could not save the allowlist. ")+err.Error(), settingsErrorInk)
					return
				}
				savedAllowlist = filter.Allowlist()
				allowlist.SetText(savedAllowlist)
				setSettingsMessage(message, d.text("Đã lưu danh sách cho phép.", "Allowlist saved."), desktopGreen)
				render()
			}),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	dialog.Closing().Attach(func(cancel *bool, _ walk.CloseReason) { *cancel = busy })
	setSettingsVisible(message, false)
	render()
	defer d.watchSettingsDialog(dialog, render)()
	dialog.Run()
}

func (d *desktop) youtubeExtensionSettings(owner walk.Form) {
	var dialog *walk.Dialog
	var open, closeButton *walk.PushButton
	var result *walk.TextLabel
	folder, err := youtubeExtensionFolder()
	steps := []declarative.Widget{
		settingsCard(d.text("1. Mở thư mục tiện ích", "1. Open the extension folder"),
			settingsText(folder, 10, desktopMuted, false)),
		settingsCard(d.text("2. Tải tiện ích đã giải nén", "2. Load the unpacked extension"),
			settingsText(d.text("Trong Chrome, mở chrome://extensions. Bật Chế độ dành cho nhà phát triển, chọn Tải tiện ích đã giải nén rồi chọn thư mục youtube-filter.",
				"In Chrome, open chrome://extensions. Turn on Developer mode, choose Load unpacked, and select the youtube-filter folder."), 10, desktopMuted, false)),
		settingsCard(d.text("3. Tải lại YouTube", "3. Reload YouTube"),
			settingsText(d.text("Tải lại các tab YouTube đang mở. Quản lý tiện ích trong Chrome.", "Reload your YouTube tabs. Manage the extension in Chrome."), 10, desktopMuted, false)),
		desktopText(&result, 9, desktopMuted, false),
	}
	settings := settingsDialog{
		window: &dialog, title: d.text("Tiện ích YouTube cho Chrome", "YouTube extension for Chrome"),
		subtitle: d.text("Tiện ích xử lý quảng cáo YouTube mà nó nhận diện được.", "The extension handles YouTube ads it can detect."),
		width:    570, height: 475, save: &open, cancel: &closeButton, body: steps,
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&closeButton, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
			settingsButton(&open, d.text("Mở thư mục", "Open folder"), func() {
				if err := windows.ShellExecute(windows.Handle(dialog.Handle()), windows.StringToUTF16Ptr("open"),
					windows.StringToUTF16Ptr(folder), nil, nil, win.SW_SHOWNORMAL); err != nil {
					setSettingsMessage(result, d.text("Không mở được thư mục tiện ích.", "Could not open the extension folder."), settingsErrorInk)
				}
			}),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	if err != nil {
		open.SetEnabled(false)
		setSettingsMessage(result, d.text("Hãy giải nén cả gói StatHop để có thư mục youtube-filter.",
			"Extract the entire StatHop package to get the youtube-filter folder."), settingsWarningInk)
	} else {
		setSettingsVisible(result, false)
	}
	dialog.Run()
}

func youtubeExtensionFolder() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(filepath.Dir(executable), "youtube-filter")
	_, err = os.Stat(filepath.Join(folder, "manifest.json"))
	return folder, err
}
