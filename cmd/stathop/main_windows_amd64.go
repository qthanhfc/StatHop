package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"github.com/skip2/go-qrcode"
	"golang.org/x/sys/windows"

	"stathop/internal/adblock"
	"stathop/internal/imagestore"
	"stathop/internal/locale"
	"stathop/internal/localnet"
	"stathop/internal/receiver"
	"stathop/internal/translation"
	"stathop/internal/updates"
	"stathop/internal/userdata"
)

//go:generate go tool rsrc -arch amd64 -manifest StatHop.manifest -ico StatHop.ico -o resources_windows_amd64.syso

func main() {
	launch := readLaunchOptions(os.Args[1:])
	next, err := run(launch)
	if err != nil {
		if launch.updated != "" {
			os.Exit(1) // The old version waits for this and comes back.
		}
		walk.MsgBox(nil, "StatHop", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if next != nil {
		finishUpdate(next, updateTimeout)
	}
}

type desktop struct {
	editor              *windowsEditTracker
	images              *imagestore.Settings
	filePaste           windowsFilePaste
	trackpad            windowsTrackpad
	remote              remoteSettings
	remoteMedia         remoteMedia
	phoneMic            desktopPhoneMic
	remoteBorder        windowsRemoteBorder
	screen              desktopScreen
	mediaApps           *windowsMediaSettings
	dnsFilter           *adblock.WindowsFilter
	remembered          *receiver.RememberedPhones
	rememberedError     error
	rememberStartup     bool
	stopAnnounce        context.CancelFunc
	name                string
	english             bool
	window              *walk.MainWindow
	tray                *walk.NotifyIcon
	pairAction          *walk.Action
	renameAction        *walk.Action
	stopAction          *walk.Action
	startMenuAction     *walk.Action
	startupAction       *walk.Action
	imageFolderAction   *walk.Action
	imageFolderButton   *walk.PushButton
	fileLocationAction  *walk.Action
	mediaAppsAction     *walk.Action
	dnsFilterAction     *walk.Action
	rememberedAction    *walk.Action
	recentFile          string
	receivedHistory     receivedFileHistory
	exitAction          *walk.Action
	networkLabel        *walk.Label
	useLocalCertificate bool
	nextLifetime        time.Duration
	pairProfile         string // the ID of a pairProfile, or "" for full access
	newCodeButton       *walk.PushButton
	networkChoice       *walk.ComboBox
	outputChoice        *walk.ComboBox
	outputLabel         *walk.Label
	outputHint          *walk.Label
	output              translation.Settings
	preferencesPath     string
	options             desktopOptions
	phoneOptions        atomic.Pointer[phoneOptions]
	agenda              agendaStore
	autoBackup          desktopBackup
	pairingCode         receiver.PairingCode
	locked, unlocking   bool
	pairUnlocked        bool // create a code after unlocking
	logs                desktopLog
	outputCodes         []translation.Language
	updatingOutput      bool
	statusText          locale.Text
	qrView              *walk.ImageView
	qr                  *walk.Bitmap
	updateView          windowsUpdateView
	transfer            windowsTransferView
	dashboard           windowsDashboard
	studio              studioView

	networks   []localnet.Candidate
	refreshing bool
	server     *receiver.Server
	listenIP   netip.Addr
	expires    time.Time
	timer      *time.Timer

	ui      sync.Mutex
	closing bool
	next    *updates.Replacement // replaces StatHop after it closes
}

// run returns a new version when StatHop closed to make room for it.
func run(launch launchOptions) (*updates.Replacement, error) {
	background := launch.background
	// Versions up to 1.0 take the second name, and two must not run together.
	for _, name := range []string{`Local\StatHop`, `Local\SyncVoice`} {
		mutex, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
		if mutex != 0 {
			defer windows.CloseHandle(mutex)
		}
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			if !background && !reopenRunningInstance() {
				walk.MsgBox(nil, "StatHop", "StatHop is already running. Open it from the system tray.\nStatHop đang chạy. Hãy mở từ khay hệ thống.", walk.MsgBoxOK|walk.MsgBoxIconInformation)
			}
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	moved := errors.Join(userdata.Move(), renameStartupShortcut())

	icon, err := walk.NewIconFromResourceId(2)
	if err != nil {
		icon = walk.IconApplication()
	} else {
		defer icon.Dispose()
	}
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "Windows"
	}
	defaultFolder := windowsImageFolder()
	remembered, rememberedErr := receiver.OpenRememberedPhones()
	app := &desktop{
		nextLifetime: receiver.SessionLifetime,
		name:         name, editor: newWindowsEditTracker(), images: imagestore.OpenSettings(defaultFolder),
		mediaApps:  openWindowsMediaSettings(),
		remote:     readRemoteSettings(remoteSettingsPath()),
		dnsFilter:  adblock.OpenWindowsFilter(),
		remembered: remembered, rememberedError: rememberedErr,
		rememberStartup: remembered != nil && remembered.NeverPaired(),
	}
	defer app.dnsFilter.Close()
	app.restorePreferences(desktopPreferencesPath())
	app.findLastBackup()
	app.openLog(desktopLogDir())
	defer app.closeLog()
	if moved != nil {
		app.logger().Warn("settings of an earlier version", "error", moved)
	}
	if rememberedErr != nil {
		app.logger().Error("remembered phones unavailable", "error", rememberedErr)
	}
	app.filePaste.editor = app.editor
	app.remoteMedia.configure(app.remote.MediaSource, app.remote.MediaDevice, app.remote.MediaCover)
	app.remoteMedia.setSystem(app.remote.System)
	app.screen.configure(app.remote.Screen)
	app.remoteMedia.shutdownChanged = func() { app.onUI(app.showShutdown) }
	defer app.editor.Close()
	defer app.trackpad.release()
	if err := app.createWindow(icon); err != nil {
		return nil, err
	}
	defer disposeWindow(app.window)
	defer app.remoteBorder.close()
	defer func() {
		app.ui.Lock()
		app.closing = true
		app.ui.Unlock()
		app.closeServer()
	}()
	app.tray, err = walk.NewNotifyIcon(app.window)
	if err != nil {
		return nil, err
	}
	defer func() {
		app.tray.Dispose()
		app.tray.ContextMenu().Dispose()
	}()
	if err := app.setupTray(icon); err != nil {
		return nil, err
	}
	app.applyLanguage()
	app.restoreReceivedHistory(defaultFolder)
	if err := app.tray.SetVisible(true); err != nil {
		return nil, err
	}
	app.window.Closing().Attach(func(cancel *bool, _ walk.CloseReason) {
		*cancel = true
		if app.options.CloseQuits {
			app.quit()
			return
		}
		app.window.Hide()
		app.cancelPairing()
	})
	if closeReopen, err := listenForReopen(reopenWindowClass, app.reopen); err == nil {
		defer closeReopen()
	}
	app.setupMarket()
	if !background {
		if app.hasRememberedPhones() && app.startupAction.Checked() {
			if err := app.enableRememberedStartup(); err != nil {
				app.setStatus("Không cập nhật được vị trí khởi động cùng Windows.",
					"Could not update the location for Windows startup.")
			}
		}
		app.openPairing()
	} else {
		app.restoreRememberedListener()
	}
	ctx, stopCatalog := context.WithCancel(context.Background())
	defer stopCatalog()
	app.setupOverview(ctx)
	app.startStudio()
	defer app.studio.close()
	app.renderDashboard()
	defer func() {
		if c := app.dashboard.overview.collector; c != nil {
			c.Close()
		}
	}()
	go app.output.Watch(ctx, func() { app.onUI(app.refreshOutputChoices) })
	app.checkForUpdates(ctx)
	go app.watchDeliveries(ctx)
	go app.watchRemoteBorder(ctx)
	go app.watchRememberedNetworks(ctx)
	go app.dnsFilter.WatchAutomatic(ctx, uintptr(app.window.Handle()))
	app.afterLaunch(ctx, launch)
	app.window.Run()
	return app.next, nil
}

func (d *desktop) createWindow(icon *walk.Icon) error {
	size := walk.Size{Width: 1220, Height: 686}
	err := (declarative.MainWindow{
		AssignTo:   &d.window,
		Title:      "StatHop",
		Icon:       icon,
		Visible:    false,
		Size:       declarative.Size{Width: size.Width, Height: size.Height},
		MinSize:    declarative.Size{Width: 440, Height: 500},
		Font:       declarative.Font{Family: "Segoe UI", PointSize: 10},
		Background: declarative.SolidColorBrush{Color: desktopCanvas},
		Layout:     declarative.VBox{MarginsZero: true, SpacingZero: true},
		Children:   d.dashboardWidgets(),
	}).Create()
	if err == nil {
		d.transfer.surface.DropFiles().Attach(d.sendDroppedFiles)
		d.transfer.title.DropFiles().Attach(d.sendDroppedFiles)
		d.transfer.limit.DropFiles().Attach(d.sendDroppedFiles)
		d.transfer.choose.DropFiles().Attach(d.sendDroppedFiles)
		styleChooseFilesButton(d.transfer.chooseRow.Handle(), d.transfer.choose.Handle())
		err = d.window.SetSize(studioWindowSize(d.window, size))
	}
	return err
}

func (d *desktop) setupTray(icon *walk.Icon) error {
	if err := d.tray.SetIcon(icon); err != nil {
		return err
	}
	d.pairAction = walk.NewAction()
	d.pairAction.Triggered().Attach(d.openPairing)
	d.studio.inboxAction = walk.NewAction()
	d.studio.inboxAction.Triggered().Attach(func() { d.openStudioPage("inbox") })
	d.studio.settingsAction = walk.NewAction()
	d.studio.settingsAction.Triggered().Attach(func() { d.openStudioPage("settings") })
	renameMenu, err := walk.NewMenu()
	if err != nil {
		return err
	}
	d.renameAction = walk.NewMenuAction(renameMenu)
	stopMenu, err := walk.NewMenu()
	if err != nil {
		return err
	}
	d.stopAction = walk.NewMenuAction(stopMenu)
	d.startMenuAction = walk.NewAction()
	d.startMenuAction.Triggered().Attach(d.addToStartMenu)
	d.startupAction = walk.NewAction()
	if err := d.startupAction.SetCheckable(true); err != nil {
		return err
	}
	d.refreshStartupAction()
	d.startupAction.Triggered().Attach(d.toggleStartup)
	d.imageFolderAction = walk.NewAction()
	d.imageFolderAction.Triggered().Attach(d.chooseImageFolder)
	d.fileLocationAction = walk.NewAction()
	d.fileLocationAction.Triggered().Attach(d.openRecentFileLocation)
	d.fileLocationAction.SetEnabled(false)
	d.mediaAppsAction = walk.NewAction()
	d.mediaAppsAction.Triggered().Attach(d.chooseMediaApps)
	d.dnsFilterAction = walk.NewAction()
	d.dnsFilterAction.Triggered().Attach(func() { d.adBlockSettings(d.window) })
	d.rememberedAction = walk.NewAction()
	d.rememberedAction.Triggered().Attach(func() { d.manageRememberedPhones(d.window) })
	d.exitAction = walk.NewAction()
	d.exitAction.Triggered().Attach(d.quit)
	for _, action := range []*walk.Action{d.pairAction, d.studio.inboxAction, d.studio.settingsAction, d.renameAction, d.stopAction, d.rememberedAction, d.imageFolderAction, d.fileLocationAction, d.mediaAppsAction, d.dnsFilterAction, d.startMenuAction, d.startupAction, d.exitAction} {
		if err := d.tray.ContextMenu().Actions().Add(action); err != nil {
			return err
		}
	}
	d.tray.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.LeftButton {
			d.openPairing()
		}
		if button == walk.RightButton {
			d.refreshStartupAction()
		}
	})
	return nil
}

// quit undoes the network changes of the ad filter, then ends StatHop.
func (d *desktop) quit() { d.quitThen(nil) }

func (d *desktop) quitThen(next *updates.Replacement) {
	if !d.exitAction.Enabled() {
		if next != nil {
			next.Discard()
		}
		return
	}
	d.exitAction.SetEnabled(false)
	owner := uintptr(d.window.Handle())
	go func() {
		err := d.dnsFilter.Shutdown(owner)
		d.onUI(func() {
			if err != nil {
				d.exitAction.SetEnabled(true)
				if next != nil {
					next.Discard()
					d.updateProblem(err)
				}
				walk.MsgBox(d.window, "StatHop", d.text("Chưa dọn xong cấu hình mạng của StatHop.\n", "StatHop could not finish cleaning up its network settings.\n")+err.Error(), walk.MsgBoxIconWarning)
				return
			}
			d.next = next
			walk.App().Exit(0)
		})
	}()
}

func (d *desktop) updateTray() {
	server := d.server
	renameActions := d.renameAction.Menu().Actions()
	stopActions := d.stopAction.Menu().Actions()
	renameActions.Clear()
	stopActions.Clear()
	var devices []receiver.Device
	if server != nil {
		devices = server.Devices()
	}
	for _, device := range devices {
		label := strings.ReplaceAll(device.Name(d.english), "&", "&&")
		if label == "-" {
			label = "\u2060-" // Walk treats a lone dash as a menu separator.
		}
		rename := walk.NewAction()
		rename.SetText(label)
		rename.Triggered().Attach(func() { d.renameDevice(server, device) })
		renameActions.Add(rename)
		action := walk.NewAction()
		action.SetText(label)
		action.Triggered().Attach(func() { d.disconnect(server, device.ID) })
		stopActions.Add(action)
	}
	d.renameAction.SetEnabled(len(devices) > 0 && !d.locked)
	d.stopAction.SetEnabled(len(devices) > 0 && !d.locked)
	for _, action := range []*walk.Action{d.rememberedAction, d.imageFolderAction, d.mediaAppsAction, d.dnsFilterAction, d.startMenuAction, d.startupAction} {
		action.SetEnabled(!d.locked)
	}
	d.fileLocationAction.SetEnabled(d.recentFile != "" && !d.locked)
	d.renderPairingArea(devices)
	d.renderSettingsDetails()
	if len(devices) > 0 {
		d.tray.SetToolTip(fmt.Sprintf(d.text("StatHop · Thiết bị đã ghép đôi (%d)", "StatHop · Paired devices (%d)"), len(devices)))
	} else {
		d.tray.SetToolTip(d.text("StatHop · Ghép đôi điện thoại", "StatHop · Pair a phone"))
	}
}

func (d *desktop) disconnect(server *receiver.Server, deviceID uint64) {
	if d.server != server {
		return
	}
	server.Disconnect(deviceID)
	if !server.HasDevices() {
		if !d.window.Visible() && !d.hasRememberedPhones() {
			d.closeServer()
		} else if d.qr == nil {
			d.reloadNetworks()
		}
	}
	d.updateTray()
}

func (d *desktop) revokeAllPhones() {
	if !d.confirmRevokeAll() {
		return
	}
	var err error
	if d.server != nil {
		err = d.server.RevokeAll()
	} else if d.remembered != nil {
		err = d.remembered.ForgetAll()
	}
	d.phoneMic.stop()
	d.clearQR()
	d.logger().Warn("all devices revoked", "saved", err == nil)
	if err != nil {
		d.setStatus("Đã ngắt các điện thoại nhưng chưa xóa được danh sách ghi nhớ. Hãy thử lại trước khi thoát StatHop.",
			"Phones were disconnected, but the remembered list could not be cleared. Try again before you quit StatHop.")
	} else {
		d.setStatus("Đã thu hồi mọi thiết bị. Tạo mã QR mới để ghép lại.", "All devices were revoked. Create a new QR code to pair again.")
	}
	d.updateTray()
}

// openPairing shows the window. A window that was not open starts on the Devices
// page with a fresh code, whichever page it had before.
func (d *desktop) openPairing() {
	defer d.renderDashboard()
	opened := !d.window.Visible()
	if opened {
		d.studio.start()
	}
	if d.qr == nil && d.pairingCode.Digits == "" && (opened || d.server == nil || !d.server.HasDevices()) {
		// A locked window shows its code after somebody unlocked it.
		if d.pairUnlocked = d.locked; !d.locked {
			d.reloadNetworks()
		}
	}
	d.showWindow()
}

func (d *desktop) reopen() {
	if !d.window.Visible() {
		d.openPairing()
		return
	}
	d.showWindow()
}

func (d *desktop) showWindow() {
	hwnd := d.window.Handle()
	d.window.Show()
	if win.IsIconic(hwnd) {
		win.ShowWindow(hwnd, win.SW_RESTORE)
	}
	win.SetForegroundWindow(hwnd)
}

// The PC may be unattended, so a phone's shutdown request brings its cancel button forward.
func (d *desktop) showShutdown() {
	left := d.remoteMedia.shutdownIn()
	d.logger().Warn("shutdown countdown changed", "pending", left > 0)
	if left > 0 {
		d.showWindow()
	}
	d.studio.refresh()
}

func (d *desktop) reloadNetworks() {
	d.dashboard.qrExpired = false
	if d.server != nil {
		d.server.CancelPairing()
		if d.server.HasDevices() {
			d.showQR()
			return
		}
	}
	selected := d.listenIP
	networks, err := localnet.Candidates()
	if err != nil || len(networks) == 0 {
		d.closeServer()
		d.networks = nil
		d.networkChoice.SetEnabled(false)
		d.networkChoice.SetModel(nil)
		d.renderPairingArea(nil)
		d.dashboard.noNetwork = true
		onlyInternet := localnet.OnlyInternet()
		d.logger().Warn("no local network", "onlyInternet", onlyInternet, "error", err)
		if onlyInternet {
			d.setStatus("Không tạo được mã QR vì máy này chỉ có địa chỉ Internet, như VPS hoặc máy chủ thuê. Hãy cài Tailscale trên máy này và trên điện thoại, rồi tạo mã mới.",
				"No QR code, because this PC only has an internet address, like a VPS or a rented server. Install Tailscale on this PC and on the phone, then create a new code.")
			return
		}
		d.setStatus("Máy tính chưa vào mạng nội bộ. Hãy kết nối Wi-Fi hoặc mạng dây rồi tạo mã mới.",
			"This PC is not on a local network. Connect to Wi-Fi or a cable, then create a new code.")
		return
	}

	if !selected.IsValid() {
		selected = d.rememberedIP(networks)
	}
	d.setNetworks(networks, selected)
	d.showQR()
}

func (d *desktop) setNetworks(networks []localnet.Candidate, selected netip.Addr) {
	labels := make([]string, len(networks))
	index := 0
	for i, network := range networks {
		labels[i] = network.Name + " · " + network.IP.String()
		if network.IP == selected {
			index = i
		}
	}
	d.networks = networks
	d.dashboard.noNetwork = false
	d.refreshing = true
	d.networkChoice.SetModel(labels)
	d.networkChoice.SetEnabled(true)
	d.networkChoice.SetCurrentIndex(index)
	d.refreshing = false
}

// pairProfiles are the narrow rights that a phone can get from a QR code.
var pairProfiles = []struct {
	id     string
	access receiver.Access
	vi, en string
}{
	{"view", receiver.ViewDashboard, "Chỉ xem Tổng quan", "Overview only"},
	{"remote", receiver.PointerAndMedia, "Trackpad và nhạc", "Trackpad & music"},
	{"files", receiver.FilesOnly, "Chỉ gửi nhận tệp", "Files only"},
}

func (d *desktop) pairingAccess() receiver.Access {
	for _, profile := range pairProfiles {
		if profile.id == d.pairProfile {
			return profile.access
		}
	}
	return receiver.DefaultAccess
}

// profileName is empty for rights that no profile has.
func (d *desktop) profileName(access receiver.Access) string {
	for _, profile := range pairProfiles {
		if profile.access == access {
			return d.text(profile.vi, profile.en)
		}
	}
	return ""
}

// setPairProfile applies to the next code, so a visible code is replaced.
func (d *desktop) setPairProfile(id string) {
	if d.pairProfile == id {
		return
	}
	d.pairProfile = id
	if d.qr != nil {
		d.showQR()
	}
}

func (d *desktop) showQR() {
	index := d.networkChoice.CurrentIndex()
	if index < 0 || index >= len(d.networks) {
		return
	}
	ip := d.networks[index].IP
	d.setStatus("", "")
	if d.server != nil && d.listenIP != ip {
		d.server.CancelPairing()
		if d.server.HasDevices() {
			// A phone claimed the old code just as the network choice changed.
			d.refreshing = true
			index := slices.IndexFunc(d.networks, func(candidate localnet.Candidate) bool { return candidate.IP == d.listenIP })
			d.networkChoice.SetCurrentIndex(index)
			d.refreshing = false
			d.updateTray()
			return
		}
		d.closeServer()
	}
	if d.server == nil && !d.startReceiver(d.networks[index]) {
		return
	}

	address, expires := d.server.NewPairingFor(d.pairingAccess(), d.nextLifetime)
	if address == "" {
		d.qrError()
		return
	}
	qr, err := qrcode.New(address, qrcode.Medium)
	if err != nil {
		d.qrError()
		return
	}
	image, err := walk.NewBitmapFromImageForDPI(qr.Image(-6), 96)
	if err != nil {
		d.qrError()
		return
	}
	d.stopTimer()
	png, _ := qr.PNG(-6)
	d.studio.setCode(png)
	d.expires = expires
	d.dashboard.qrExpired = false
	d.setQR(image)
	d.timer = time.AfterFunc(time.Until(expires), func() {
		d.onUI(func() {
			if d.expires.Equal(expires) {
				d.dashboard.qrExpired = true
				d.clearQR()
			}
		})
	})
}

func (d *desktop) qrError() {
	d.cancelPairing()
	d.setStatus("Không tạo được mã QR. Hãy thử tạo mã mới.", "Could not create a QR code. Try creating a new one.")
}

func (d *desktop) setQR(image *walk.Bitmap) {
	if image == nil {
		d.studio.qr = ""
		d.qrView.SetImage(nil)
	} else {
		d.qrView.SetImage(image)
	}
	if d.qr != nil {
		d.qr.Dispose()
	}
	d.qr = image
	var devices []receiver.Device
	if d.server != nil {
		devices = d.server.Devices()
	}
	d.renderPairingArea(devices)
}

func (d *desktop) onPaired(server *receiver.Server, expires time.Time) {
	if d.server != server {
		return
	}
	confirmed := d.pairingCode.Digits != "" && d.pairingCode.Expires.Equal(expires)
	if confirmed || d.expires.Equal(expires) || (expires.IsZero() && d.qr != nil && len(server.Devices()) == 1) {
		if expires.IsZero() {
			server.CancelPairing()
		}
		d.clearQR()
		d.setStatus("", "")
	}
	if d.rememberStartup && d.hasRememberedPhones() {
		d.rememberStartup = false
		if err := d.enableRememberedStartup(); err != nil {
			d.setStatus("Đã ghi nhớ điện thoại. Bật Khởi động cùng Windows trong khay để nối lại sau khi mở máy.",
				"Phone remembered. Enable Start with Windows in the tray for pairing after a restart.")
		} else {
			d.setStatus("Đã ghi nhớ điện thoại. Mở lại bằng dấu trang trên điện thoại.", "Phone remembered. Open its bookmark to reconnect.")
		}
	}
	d.updateTray()
}

func (d *desktop) onUI(callback func()) {
	d.ui.Lock()
	defer d.ui.Unlock()
	if !d.closing {
		d.window.Synchronize(callback)
	}
}

func (d *desktop) stopTimer() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.expires = time.Time{}
}

// showPairingCode replaces the QR code with the number that the phone must repeat.
func (d *desktop) showPairingCode(server *receiver.Server, code receiver.PairingCode) {
	if d.server != server {
		return
	}
	d.clearQR()
	switch {
	case code.Digits != "":
		d.pairingCode = code
		digits := code.Digits[:3] + " " + code.Digits[3:]
		d.setStatus("Nhập mã "+digits+" trên "+code.Device+" để hoàn tất ghép đôi.", "Enter "+digits+" on the "+code.DeviceEN+" to finish pairing.")
	case code.Refused:
		d.setStatus("Mã xác nhận bị nhập sai 3 lần nên đã hủy ghép đôi. Tạo mã QR mới để thử lại.",
			"Pairing was canceled after 3 wrong codes. Create a new QR code to try again.")
	default:
		d.dashboard.qrExpired = true
		d.setStatus("", "")
	}
	d.updateTray()
}

func (d *desktop) clearQR() {
	d.pairingCode = receiver.PairingCode{}
	d.stopTimer()
	d.setQR(nil)
}

func (d *desktop) cancelPairing() {
	d.dashboard.qrExpired = false
	if d.server != nil {
		d.server.CancelPairing()
		if !d.server.HasDevices() && !d.hasRememberedPhones() {
			d.closeServer()
			return
		}
		if d.qr != nil || d.pairingCode.Digits != "" {
			d.setStatus("", "")
		}
	}
	d.clearQR()
}

func (d *desktop) closeServer() {
	d.phoneMic.stop()
	if d.stopAnnounce != nil {
		d.stopAnnounce()
		d.stopAnnounce = nil
	}
	if d.server != nil {
		d.server.Close()
		d.server = nil
	}
	d.remoteBorder.hide()
	d.clearQR()
	d.listenIP = netip.Addr{}
}

// disposeWindow lets a running layout finish first. Walk sends its result to a
// channel that Dispose closes, which would end StatHop with a panic.
func disposeWindow(window *walk.MainWindow) {
	window.SetSuspended(true)
	time.Sleep(200 * time.Millisecond)
	window.Dispose()
}
