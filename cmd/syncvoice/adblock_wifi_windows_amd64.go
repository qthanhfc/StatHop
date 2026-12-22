package main

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"

	"syncvoice/internal/adblock"
	"syncvoice/internal/localnet"
)

func (d *desktop) wifiDNSSettings(owner walk.Form) {
	d.showWiFiDNSSettings(owner, d.dnsFilter)
}

func (d *desktop) showWiFiDNSSettings(owner walk.Form, filter desktopDNSFilter) {
	var dialog *walk.Dialog
	var panel *walk.Composite
	var status, address, result *walk.TextLabel
	var blocked *walk.Label
	var toggle, copyAddress, closeButton *walk.PushButton
	busy := false
	render := func() {
		state := filter.WiFiShareState()
		active := state.Address.IsValid()
		toggle.SetEnabled(!busy)
		closeButton.SetEnabled(!busy)
		copyAddress.SetEnabled(active && !busy)
		action, heading := d.text("Bật chia sẻ", "Turn on sharing"), d.text("Đang tắt", "Off")
		color, background := desktopInk, desktopCanvas
		if active {
			action, heading = d.text("Dừng chia sẻ", "Stop sharing"), d.text("Đang chia sẻ qua mạng riêng", "Sharing on the private network")
			color, background = desktopGreen, settingsSuccess
			if !state.Paused.IsZero() {
				heading = d.text("Tạm dừng lọc đến ", "Filtering paused until ") + state.Paused.Local().Format("15:04")
				color, background = settingsWarningInk, settingsWarning
			}
		}
		if busy {
			heading = d.text("Đang cập nhật chia sẻ DNS…", "Updating DNS sharing…")
			color, background = desktopInk, desktopCanvas
		}
		if toggle.Text() != action {
			toggle.SetText(action)
			fitSettingsButton(toggle)
		}
		setSettingsMessage(status, heading, color)
		setSettingsPanelColor(panel, background)
		if active {
			address.SetText(state.Address.String())
			blocked.SetText(fmt.Sprint(state.BlockedQueries))
		} else {
			address.SetText("—")
			blocked.SetText("—")
		}
	}
	changeSharing := func() {
		if busy {
			return
		}
		disable := filter.WiFiShareState().Address.IsValid()
		var ip netip.Addr
		if !disable {
			ip = d.wifiShareAddress()
		}
		handle := uintptr(dialog.Handle())
		busy = true
		setSettingsMessage(result, "", desktopMuted)
		render()
		go func() {
			var err error
			if disable {
				err = filter.DisableWiFiShare()
			} else {
				err = filter.EnableWiFiShare(handle, ip)
			}
			d.onUI(func() {
				if dialog.IsDisposed() {
					return
				}
				busy = false
				render()
				if err == nil {
					return
				}
				var message string
				switch {
				case errors.Is(err, windows.ERROR_CANCELLED):
					message = d.text("Windows chưa cấp quyền chia sẻ DNS. Hãy thử lại khi sẵn sàng.", "Windows did not grant DNS sharing permission. Retry when ready.")
				case errors.Is(err, adblock.ErrWiFiAddress):
					message = d.text("Hãy kết nối PC và iPhone vào cùng mạng rồi mở lại mã QR.", "Connect the PC and iPhone to the same network and reopen the QR code.")
				case errors.Is(err, adblock.ErrWiFiPrivateNetwork):
					message = d.text("Chọn mạng được đánh dấu Riêng tư trong Windows rồi thử lại.", "Choose a network marked Private in Windows and try again.")
				default:
					message = d.text("Không cập nhật được chia sẻ qua Wi-Fi. ", "Could not update Wi-Fi sharing. ") + err.Error()
				}
				setSettingsMessage(result, message, settingsErrorInk)
			})
		}()
	}
	addressText := desktopText(&address, 15, desktopInk, true)
	addressText.Font.Family = "Consolas"
	ipCard := settingsCard(d.text("DNS cho iPhone", "DNS for iPhone"),
		addressText,
		settingsRow(settingsButton(&copyAddress, d.text("Sao chép", "Copy"), func() {
			state := filter.WiFiShareState()
			if busy || !state.Address.IsValid() {
				render()
				return
			}
			if err := walk.Clipboard().SetText(state.Address.String()); err != nil {
				setSettingsMessage(result, d.text("Chưa sao chép được địa chỉ DNS.", "Could not copy the DNS address."), settingsErrorInk)
				return
			}
			setSettingsMessage(result, d.text("Đã sao chép địa chỉ DNS.", "DNS address copied."), desktopGreen)
		}), declarative.HSpacer{}),
	)
	queryCount := settingsInlineText(&blocked, "", 17, desktopInk, true)
	queryCount.MinSize = declarative.Size{Width: 120}
	queriesCard := settingsCard(d.text("Truy vấn bị chặn qua Wi-Fi", "Queries blocked over Wi-Fi"),
		settingsRow(queryCount, declarative.HSpacer{}),
		settingsText(d.text("Trong phiên chia sẻ này", "In this sharing session"), 9, desktopMuted, false),
	)
	ipCard.MinSize = declarative.Size{Width: 164}
	queriesCard.MinSize = ipCard.MinSize
	settings := settingsDialog{
		window: &dialog, title: d.text("Chia sẻ bộ lọc qua Wi-Fi", "Share filter over Wi-Fi"),
		subtitle: d.text("Dùng PC làm máy chủ DNS cho điện thoại trong cùng mạng riêng.", "Use this PC as the DNS server for phones on the same private network."),
		width:    620, height: 650, save: &toggle, cancel: &closeButton,
		body: []declarative.Widget{
			settingsStatusPanel(&panel, desktopCanvas,
				desktopText(&status, 13, desktopInk, true),
				settingsText(d.text("Windows có thể hỏi quyền cho phép truy vấn DNS trên mạng riêng.",
					"Windows may ask to allow DNS queries on the private network."), 9, desktopMuted, false),
			),
			declarative.Composite{
				Layout:   declarative.Grid{Columns: 2, MarginsZero: true, Spacing: 8, Alignment: declarative.AlignHNearVNear},
				Children: []declarative.Widget{ipCard, queriesCard},
			},
			settingsCard(d.text("Trên iPhone", "On your iPhone"),
				settingsText(d.text("1. Kết nối iPhone vào cùng mạng với PC.", "1. Connect the iPhone to the same network as the PC."), 10, desktopInk, false),
				settingsText(d.text("2. Mở Cài đặt → Wi-Fi → ⓘ cạnh tên mạng → Định cấu hình DNS → Thủ công.",
					"2. Open Settings → Wi-Fi → ⓘ beside the network → Configure DNS → Manual."), 10, desktopInk, false),
				settingsText(d.text("3. Trong Máy chủ DNS, chỉ giữ địa chỉ hiển thị ở trên rồi bấm Lưu.",
					"3. Under DNS Servers, keep only the address shown above and tap Save."), 10, desktopInk, false),
				settingsText(d.text("Tạm dừng và danh sách cho phép dùng chung với bộ lọc trên PC.",
					"Pause and allowlist settings are shared with the PC filter."), 9, desktopMuted, false),
			),
			settingsNotice(d.text("Trước khi dừng chia sẻ, thoát StatHop hoặc cho PC ngủ, đặt DNS của iPhone về Tự động hoặc cấu hình cũ.",
				"Set the iPhone’s DNS back to Automatic or its previous setting before stopping sharing, quitting StatHop, or putting the PC to sleep.")),
			desktopText(&result, 9, desktopMuted, false),
		},
		footer: []declarative.Widget{
			declarative.HSpacer{},
			settingsButton(&closeButton, d.text("Đóng", "Close"), func() { dialog.Cancel() }),
			settingsButton(&toggle, d.text("Bật chia sẻ", "Turn on sharing"), changeSharing),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	dialog.Closing().Attach(func(cancel *bool, _ walk.CloseReason) { *cancel = busy })
	setSettingsVisible(result, false)
	render()
	defer d.watchSettingsDialog(dialog, render)()
	dialog.Run()
}

func (d *desktop) wifiShareAddress() netip.Addr {
	if d.listenIP.IsValid() {
		return d.listenIP
	}
	if index := d.networkChoice.CurrentIndex(); index >= 0 && index < len(d.networks) {
		return d.networks[index].IP
	}
	networks, _ := localnet.Candidates()
	if len(networks) > 0 {
		return networks[0].IP
	}
	return netip.Addr{}
}
