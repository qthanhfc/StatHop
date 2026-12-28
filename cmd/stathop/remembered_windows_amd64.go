package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"golang.org/x/sys/windows"

	"stathop/internal/localnet"
	"stathop/internal/receiver"
)

const rememberedPort = 47745

func (d *desktop) hasRememberedPhones() bool {
	return d.remembered != nil && d.remembered.HasPhones()
}

func (d *desktop) startReceiver(network localnet.Candidate) bool {
	site, siteErr := receiver.ReadSiteTLS()
	if siteErr != nil {
		d.logger().Error("HTTPS configuration unavailable", "error", siteErr)
		d.setStatus("Không đọc được cấu hình HTTPS trên PC.", "Could not read PC HTTPS configuration.")
		return false
	}
	var managed *receiver.SiteTLS
	if site.Enabled() {
		managed = &site
	}
	var host string
	var port uint16
	var stop context.CancelFunc
	if d.remembered != nil {
		port = rememberedPort
		savedHost, useIP := d.remembered.Endpoint()
		// Tailscale does not carry the announcement of a .local name.
		if managed == nil && !d.useLocalCertificate && !useIP && !network.Tailnet {
			cancel, err := localnet.Announce(network, savedHost, port, func(error) {
				d.onUI(func() {
					d.logger().Warn("local name not advertised")
					if d.stopAnnounce != nil && d.listenIP == network.IP {
						d.setStatus("Không công bố được tên .local. Điện thoại vẫn kết nối được bằng địa chỉ IP.",
							"Could not advertise the .local name. Phones can still connect with the IP address.")
					}
				})
			})
			if err == nil {
				host, stop = savedHost, cancel
			}
		}
	}
	server, err := receiver.Listen(network.IP, d.name, typeText, func(server *receiver.Server, expires time.Time) {
		d.onUI(func() { d.onPaired(server, expires) })
	}, receiver.SendOptions{
		SiteTLS: managed, PrivateTLS: d.useLocalCertificate,
		LANHost: host, Port: port, Remembered: d.remembered, Tailnet: network.Tailnet,
		RememberedInterface: network.Name,
		ReceivePolicy:       d.images.Policy, ProtectDocument: protectReceivedDocument,
		DisplayOutput: d.output.Selected, SelectedOutput: d.output.Selected, CaptureFocus: captureWindowsFocus, TrackInsertion: d.editor.Insert,
		TranslationStatus: d.output.Status,
		PasteFormatted:    d.filePaste.pasteFormatted,
		CopyText:          d.filePaste.copyText,
		Images:            receiver.ImageOptions{Folder: d.images.Folder, CapturePaste: d.filePaste.captureImage},
		Documents:         receiver.DocumentOptions{Folder: d.images.Folder, CapturePaste: d.filePaste.captureDocument},
		ReceivedFile:      d.fileReceived,
		CaptureScanText:   d.filePaste.captureScanText,
		FilePicker:        receiver.FilePickerOptions{Capture: captureWindowsFilePicker},
		Trackpad:          d.trackpad.options(),
		Screen:            d.screenOptions(),
		Media: d.mediaApps.mediaOptions(d.editor, &d.remoteMedia, d.running,
			func() bool { return d.currentPhoneOptions().display.Private }),
		RemoteLAN:      network.Subnet,
		OutboundFiles:  true,
		Dashboard:      d.phoneDashboard,
		Calendar:       receiver.CalendarOptions{Read: d.phoneAgenda, Change: d.agenda.change, OpenMeeting: d.openMeeting},
		Market:         d.dashboard.overview.market,
		Appearance:     d.phoneAppearance,
		ConfirmPairing: d.confirmsPairing,
		PairingCode: func(server *receiver.Server, code receiver.PairingCode) {
			d.onUI(func() { d.showPairingCode(server, code) })
		},
		Log: d.logger(),
	})
	if err != nil {
		if stop != nil {
			stop()
		}
		d.logger().Error("receiver not started", "error", err)
		if port != 0 && (errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)) {
			d.setStatus(fmt.Sprintf("Không tạo được mã QR vì cổng %d đang bận. Có thể StatHop đang chạy trong phiên đăng nhập Windows khác. Hãy thoát nó rồi tạo mã mới.", port),
				fmt.Sprintf("No QR code, because port %d is in use. StatHop may be running in another Windows session. Quit it there, then create a new code.", port))
			return false
		}
		d.setStatus("Không mở được bộ nhận StatHop: "+err.Error(), "Could not start the StatHop receiver: "+err.Error())
		return false
	}
	server.SetTrackpadIdleTimeout(time.Duration(d.remote.IdleMinutes) * time.Minute)
	server.SetTrackpadPreferences(d.remote.Trackpad)
	d.server, d.listenIP, d.stopAnnounce = server, network.IP, stop
	d.logger().Info("receiver started", "https", managed != nil || d.useLocalCertificate, "localName", host != "")
	return true
}

func (d *desktop) restoreRememberedListener() {
	if d.hasRememberedPhones() {
		if networks, err := localnet.Candidates(); err == nil {
			d.refreshRememberedListener(networks)
		}
	}
}

func (d *desktop) watchRememberedNetworks(ctx context.Context) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if d.hasRememberedPhones() {
				if networks, err := localnet.Candidates(); err == nil {
					d.onUI(func() { d.refreshRememberedListener(networks) })
				}
			}
		}
	}
}

func (d *desktop) refreshRememberedListener(networks []localnet.Candidate) {
	if !d.hasRememberedPhones() {
		return
	}
	preferred := d.rememberedIP(networks)
	if d.server != nil && slices.ContainsFunc(networks, func(network localnet.Candidate) bool { return network.IP == d.listenIP }) {
		if !preferred.IsValid() || preferred == d.listenIP || d.qr != nil || d.server.HasDevices() {
			return
		}
	}
	if d.server != nil {
		d.closeServer()
		d.updateTray()
	}
	if len(networks) == 0 {
		return
	}
	d.setNetworks(networks, preferred)
	if d.window.Visible() {
		d.showQR()
	} else if index := d.networkChoice.CurrentIndex(); index >= 0 && index < len(networks) {
		d.startReceiver(networks[index])
	}
}

func (d *desktop) rememberedIP(networks []localnet.Candidate) netip.Addr {
	if d.hasRememberedPhones() {
		name := d.remembered.Network()
		for _, network := range networks {
			if network.Name == name {
				return network.IP
			}
		}
	}
	return netip.Addr{}
}
