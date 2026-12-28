package main

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	wv "github.com/wailsapp/go-webview2/pkg/edge"
	loader "github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"

	"stathop/internal/market"
	"stathop/internal/overview"
	"stathop/internal/receiver"
	ui "stathop/internal/receiver/web"
	"stathop/internal/running"
	"stathop/internal/userdata"
)

//go:embed studio/*.html studio/*.css studio/*.js
var studioAssets embed.FS

//go:embed stathop-windows-icon-64.png
var studioIconPNG []byte

// Keep the existing default width and derive a 16:9 height that fits the work area.
// Walk sizes are in logical pixels, whereas the work area is in physical pixels.
func studioWindowSize(w *walk.MainWindow, fallback walk.Size) walk.Size {
	var m win.MONITORINFO
	m.CbSize = uint32(unsafe.Sizeof(m))
	if !win.GetMonitorInfo(win.MonitorFromWindow(w.Handle(), win.MONITOR_DEFAULTTONEAREST), &m) {
		return fallback
	}
	width := w.IntTo96DPI(int(m.RcWork.Right - m.RcWork.Left))
	height := w.IntTo96DPI(int(m.RcWork.Bottom - m.RcWork.Top))
	width = max(440, min(1456, width-32))
	return walk.Size{Width: width, Height: max(500, min((width*9+8)/16, height-32))}
}

// No management URL is created. Only this embedded page can post device actions.
func studioPage(nonce string, english bool) string {
	read := func(name string) string {
		data, _ := studioAssets.ReadFile("studio/" + name)
		if strings.HasSuffix(name, ".html") {
			return ui.Released(string(data))
		}
		return string(data)
	}
	pages := read("layout.html") + read("sources.html") + read("alerts.html") + read("remote.html") + read("inbox.html") + read("settings.html")
	lang := "vi"
	if english {
		lang = "en"
	}
	page := strings.NewReplacer("__LANG__", lang, "__NONCE__", nonce, "__CSS__", ui.DesktopStyles()+read("devices.css")+read("pages.css")+read("desktop.css")+read("market.css"),
		"__PAGES__", pages+receiver.ShortcutGlyphs(), "__SETUP__", read("setup.html"), "__JS__", strings.Join([]string{read("language.js"), read("pages.js"), read("desktop.js"), read("utilities.js"), read("weather.js"), read("market.js"), read("additional-ai.js"), read("transfers.js"), read("devices.js"), read("layout.js"), read("alerts.js"), read("remote.js"), read("settings.js")}, "\n")).Replace(read("devices.html"))
	icon := "data:image/png;base64," + base64.StdEncoding.EncodeToString(studioIconPNG)
	preview := base64.StdEncoding.EncodeToString([]byte(shareFonts(receiver.DashboardPreview(nonce), page)))
	providerIcon := func(provider string) string {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(receiver.DashboardProviderIcon(provider))
	}
	return strings.NewReplacer("__APP_ICON__", icon, "__PHONE_PREVIEW__", preview,
		"__AI_ICON_CLAUDE__", providerIcon("claude"), "__AI_ICON_CODEX__", providerIcon("codex"),
		"__AI_ICON_ANTIGRAVITY__", providerIcon("antigravity")).Replace(page)
}

var embeddedFont = regexp.MustCompile(`data:font/woff2;base64,[A-Za-z0-9+/=]+`)

// shareFonts replaces the fonts of the phone preview that the page has too by
// their place in the page. The browser refuses a page of 1.5 MB, and layout.js
// puts the fonts back when somebody opens the preview.
func shareFonts(preview, page string) string {
	fonts := embeddedFont.FindAllString(page, -1)
	return embeddedFont.ReplaceAllStringFunc(preview, func(font string) string {
		if i := slices.Index(fonts, font); i >= 0 {
			return "page-font:" + strconv.Itoa(i) + ";"
		}
		return font
	})
}

// All COM objects and callbacks live on the Walk UI thread. Keep each callback
// reachable until the controller closes.
type studioView struct {
	alerts desktopAlerts
	studioSession
	layouts                               studioLayoutEditor
	owner                                 *desktop
	host, placeholder                     *walk.Composite
	notice                                *walk.TextLabel
	controller                            *wv.ICoreWebView2Controller
	browser                               *wv.ICoreWebView2
	created, navigation, messages, failed *studioHandler
	loadTimeout                           *time.Timer
	ready, closed, firstNavigation        bool
	nonce, previous, qr                   string
	page                                  string
	remoteFeedback                        string
	mediaChoicesBusy, iconsBusy           bool
	iconsPosted                           int
	mediaChoicesRead                      time.Time
	mediaSources, mediaDevices            []mediaChoice
	server                                *receiver.Server
	generation                            uint64
}

// start opens the Devices page, where the QR code is.
func (s *studioView) start() { s.page, s.jump, s.feedback = "devices", "devices", "" }

func (d *desktop) startStudio() {
	s := &d.studio
	s.owner = d
	dir, err := userdata.Cache()
	if err != nil {
		s.unavailable()
		return
	}
	s.start()
	s.nonce = rand.Text()
	s.loadLayouts()
	s.host.SizeChanged().Attach(s.resize)
	s.loadTimeout = time.AfterFunc(15*time.Second, func() {
		d.onUI(func() {
			if !s.ready && !s.closed {
				s.unavailable()
			}
		})
	})
	if err = loader.CreateCoreWebView2EnvironmentWithOptions(s, loader.WithUserDataFolder(filepath.Join(dir, "WebView2"))); err != nil {
		s.unavailable()
	}
}

// These four event registrations are private in pkg/edge. Bind the stable
// ICoreWebView2 ABI here to keep setup asynchronous on Walk's existing UI loop.
type studioHandler struct {
	table *[4]uintptr
	owner *studioView
}

func studioCallback(s *studioView, fn any) *studioHandler {
	return &studioHandler{&[4]uintptr{
		windows.NewCallback(func(_ uintptr, _ uintptr, _ uintptr) uintptr { return 0x80004002 }),
		windows.NewCallback(func(_ uintptr) uintptr { return 1 }),
		windows.NewCallback(func(_ uintptr) uintptr { return 1 }),
		windows.NewCallback(fn),
	}, s}
}
func studioMethod(ptr unsafe.Pointer, slot int) wv.ComProc {
	table := *(*unsafe.Pointer)(ptr)
	return *(*wv.ComProc)(unsafe.Add(table, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
}

func (s *studioView) EnvironmentCompleted(code loader.HRESULT, raw *loader.ICoreWebView2Environment) loader.HRESULT {
	if s.closed {
		return 0
	}
	if code < 0 || raw == nil {
		s.unavailable()
		return 0
	}
	s.created = studioCallback(s, studioControllerReady)
	// ICoreWebView2Environment.CreateCoreWebView2Controller
	hr, _, _ := studioMethod(unsafe.Pointer(raw), 3).Call(uintptr(unsafe.Pointer(raw)), uintptr(s.host.Handle()), uintptr(unsafe.Pointer(s.created)))
	if hr != 0 {
		s.unavailable()
	}
	return 0
}

func studioControllerReady(h *studioHandler, code uintptr, c *wv.ICoreWebView2Controller) uintptr {
	s := h.owner
	if s.closed {
		return 0
	}
	if code != 0 || c == nil {
		s.unavailable()
		return 0
	}
	c.AddRef()
	s.controller = c
	_ = c.PutIsVisible(false)
	b, err := c.GetCoreWebView2()
	if err != nil || b == nil {
		s.unavailable()
		return 0
	}
	s.browser = b
	settings, err := b.GetSettings()
	if err != nil {
		s.unavailable()
		return 0
	}
	_ = settings.PutAreHostObjectsAllowed(false)
	_ = settings.PutAreDefaultContextMenusEnabled(false)
	_ = settings.PutAreDevToolsEnabled(false)
	_ = settings.PutAreBrowserAcceleratorKeysEnabled(false)
	settings.Release()
	s.navigation = studioCallback(s, studioNavigation)
	s.messages = studioCallback(s, studioMessage)
	s.failed = studioCallback(s, studioFailed)
	const (
		addNavigationStarting = 7
		addProcessFailed      = 25
		addWebMessageReceived = 34
	)
	for slot, handler := range map[int]*studioHandler{addNavigationStarting: s.navigation, addWebMessageReceived: s.messages, addProcessFailed: s.failed} {
		var cookie int64
		hr, _, _ := studioMethod(unsafe.Pointer(b), slot).Call(uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(handler)), uintptr(unsafe.Pointer(&cookie)))
		if hr != 0 {
			s.unavailable()
			return 0
		}
	}
	s.firstNavigation = true
	if err := b.NavigateToString(studioPage(s.nonce, s.owner.english)); err != nil {
		s.unavailable()
	}
	return 0
}

func studioNavigation(h *studioHandler, _ uintptr, args unsafe.Pointer) uintptr {
	// Accept only the one initial NavigateToString. Disable reload, drops and links.
	if h.owner.firstNavigation {
		h.owner.firstNavigation = false
		return 0
	}
	// ICoreWebView2NavigationStartingEventArgs.put_Cancel
	studioMethod(args, 8).Call(uintptr(args), 1)
	return 0
}

type studioAction struct {
	Alert      *alertEdit
	Value, Key string
	Recipients []uint64
	VPS        *studioServerForm
	AISource   *additionalAIForm
	Layout     *studioLayoutRequest
	Shortcut   *shortcutEdit
	paths      []string
	Nonce      string
	Action     string
	Page       string
	ID         uint64
	Generation uint64
}

func studioPageName(page string) bool {
	switch page {
	case "layout", "sources", "alerts", "remote", "inbox", "devices", "settings":
		return true
	}
	return false
}

func studioMessage(h *studioHandler, _ *wv.ICoreWebView2, args *wv.ICoreWebView2WebMessageReceivedEventArgs) uintptr {
	s := h.owner
	source, err := args.GetSource()
	if s.closed || err != nil || source != "about:blank" {
		return 0
	}
	text, err := args.TryGetWebMessageAsString()
	var request studioAction
	if err != nil || len(text) > 8192 || json.Unmarshal([]byte(text), &request) != nil || request.Nonce != s.nonce {
		return 0
	}
	if request.Action == "drop" && s.ready && s.page == "inbox" {
		request.paths = studioDropFiles(args)
	}
	s.owner.onUI(func() {
		if !s.closed {
			s.action(request)
		}
	})
	return 0
}

func studioFailed(h *studioHandler, _, _ uintptr) uintptr {
	s := h.owner
	s.owner.onUI(func() {
		if !s.closed {
			s.unavailable()
		}
	})
	return 0
}

func (s *studioView) resize() {
	if !s.ready || s.controller == nil {
		return
	}
	bounds := s.host.ClientBoundsPixels()
	_ = s.controller.PutBounds(wv.Rect{Right: int32(bounds.Width), Bottom: int32(bounds.Height)})
}

func (s *studioView) close() {
	s.closed = true
	if s.loadTimeout != nil {
		s.loadTimeout.Stop()
	}
	if s.controller != nil {
		studioMethod(unsafe.Pointer(s.controller), 24).Call(uintptr(unsafe.Pointer(s.controller))) // Close
		if s.browser != nil {
			s.browser.Release()
		}
		s.controller.Release()
	}
}

func (s *studioView) unavailable() {
	if s.loadTimeout != nil {
		s.loadTimeout.Stop()
	}
	s.ready = false
	s.previous = ""
	if s.controller != nil {
		_ = s.controller.PutIsVisible(false)
	}
	d := s.owner
	s.notice.SetText(d.text(
		"Không mở được StatHop. Kiểm tra Microsoft Edge WebView2 Runtime rồi thoát và mở lại ứng dụng.",
		"StatHop couldn’t open. Check Microsoft Edge WebView2 Runtime, then quit and reopen the app.",
	))
	s.host.SetVisible(false)
	s.placeholder.SetVisible(true)
}

func (s *studioView) action(r studioAction) {
	d := s.owner
	if r.Action == "ready" && !s.ready {
		if s.loadTimeout != nil {
			s.loadTimeout.Stop()
		}
		s.ready = true
		s.placeholder.SetVisible(false)
		s.host.SetVisible(true)
		s.resize()
		_ = s.controller.PutIsVisible(true)
		s.refresh()
		return
	}
	if !s.ready || r.Generation != s.generation || d.server != s.server || !d.window.Visible() {
		return
	}
	if d.locked {
		switch r.Action {
		case "unlock":
			d.unlock()
		case "cancel-shutdown":
			s.desktopAction(r)
			s.refresh()
		}
		return
	}
	if s.desktopAction(r) {
		s.refresh()
		return
	}
	switch r.Action {
	case "page":
		s.jump = ""
		if r.Page == "setup" || studioPageName(r.Page) {
			s.page = r.Page
			s.feedback = ""
			s.remoteFeedback = ""
			if r.Page == "setup" {
				// First setup is for the owner's phone.
				d.setPairProfile("")
			}
		}
	case "pair":
		d.reloadNetworks()
	case "pair-access":
		if r.Value == "full" {
			d.setPairProfile("")
		}
		for _, profile := range pairProfiles {
			if r.Value == profile.id {
				d.setPairProfile(profile.id)
			}
		}
	case "revoke-all":
		d.revokeAllPhones()
	case "remote":
		d.chooseMediaApps()
	case "remote-pause", "remote-resume", "remote-border", "remote-idle", "trackpad-setting", "media-setting", "system-setting", "screen-setting", "screen-stop", "screen-forget",
		"mic-start", "mic-stop", "mic-copy":
		s.remoteAction(r)
	case "shortcut-save", "shortcut-move":
		s.shortcutAction(r)
	case "remembered":
		d.manageRememberedPhones(d.window)
	case "access", "rename", "disconnect":
		server := d.server
		if server == nil {
			return
		}
		for _, device := range server.Devices() {
			if device.ID != r.ID {
				continue
			}
			switch r.Action {
			case "access":
				d.deviceSettings(d.server, device)
			case "rename":
				d.renameDevice(d.server, device)
			case "disconnect":
				if walk.MsgBox(d.window, "StatHop", d.text("Ngắt kết nối với "+device.Name(false)+"?", "Disconnect "+device.Name(true)+"?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
					d.disconnect(server, device.ID)
				}
			}
			break
		}
	}
	s.refresh()
}

type studioDevice struct {
	CanReceive, Pointer, Media, Launch bool
	ID                                 uint64
	Name, Model, Profile, Expires      string
	Online                             bool
}
type studioState struct {
	studioDesktop
	Generation               uint64
	Phones                   []studioDevice
	QR, Origin, Port, Notice string
	Expires                  int64
	ShutdownIn               int64
	ShutdownWait             *running.Wait `json:",omitempty"`
	Expired                  bool
	NoNetwork                bool
	Page, Name, Version      string
	English, Startup         bool
	PairProfile              string
	TypedAddress, TypedCode  string
	PairDigits, PairDevice   string
	Options                  desktopOptions
	Locked, Unlocking        bool
	PhoneStyle               string `json:",omitempty"`
	Apps                     []string
	Snapshot                 *overview.PhoneDashboard
	Prices                   *market.View `json:",omitempty"`
	Remote                   studioRemoteControl
	Shortcuts                []shortcutEdit
	ShortcutIcons            map[string]string // PNG data by ID. Null means that nothing changed.
	iconRevision             int
}

func (s *studioView) refresh() {
	if s.closed || !s.ready {
		return
	}
	d := s.owner
	if s.server != d.server {
		s.feedback = ""
		s.remoteFeedback = ""
		s.received = nil
		s.sourcePhone = 0
		s.server = d.server
		s.generation++
	}
	if d.locked {
		s.post(studioState{Generation: s.generation, Phones: []studioDevice{}, English: d.english, Locked: true, Unlocking: d.unlocking,
			ShutdownIn: d.remoteMedia.shutdownIn().Milliseconds(), ShutdownWait: d.remoteMedia.shutdownWait().Unnamed(), studioDesktop: studioDesktop{Feedback: s.feedback}})
		return
	}
	state := studioState{Generation: s.generation, Phones: []studioDevice{}, Notice: d.statusText.In(d.english), Expired: d.dashboard.qrExpired,
		NoNetwork: d.dashboard.noNetwork}
	state.Page, state.Name, state.Version = s.page, d.name, d.updateView.state.CurrentVersion
	state.PairProfile = d.pairProfile
	state.Options, state.Unlocking = d.options, d.unlocking
	if code := d.pairingCode; code.Digits != "" {
		state.PairDigits, state.PairDevice = code.Digits, code.Device
		if d.english {
			state.PairDevice = code.DeviceEN
		}
		state.Expires = code.Expires.UnixMilli()
	}
	state.English, state.Startup = d.english, d.startupAction != nil && d.startupAction.Checked()
	if d.mediaApps != nil {
		d.mediaApps.mu.RLock()
		for _, app := range d.mediaApps.selected {
			state.Apps = append(state.Apps, app.Name)
			state.AppIDs = append(state.AppIDs, app.id())
			kind := app.Kind
			if kind == "" {
				kind = "app"
			}
			state.Shortcuts = append(state.Shortcuts, shortcutEdit{ID: app.id(), Name: app.Name, Kind: kind, Target: app.Target, Color: app.Color, Confirm: app.Confirm, WorkingDir: app.WorkingDir, Arguments: app.Arguments, Packaged: app.PackageID != "", Glyph: app.glyph()})
		}
		d.mediaApps.mu.RUnlock()
		if s.page == "remote" {
			var missing []string
			state.ShortcutIcons, state.iconRevision, missing = d.mediaApps.iconChanges(s.iconsPosted)
			s.loadShortcutIcons(missing)
		}
	}
	state.Snapshot = d.dashboard.overview.phoneSnapshot.Load()
	if s.page == "layout" {
		// The editor previews exactly what the phone shows.
		if state.Snapshot != nil {
			view := d.phoneView(*state.Snapshot, time.Now())
			view.Market = d.dashboard.overview.market.Enabled()
			state.Snapshot = &view
			if view.Market {
				prices := d.marketView(4)
				state.Prices = &prices
			}
		}
		state.PhoneStyle = d.options.Appearance.CSS()
	}
	if d.qr != nil && time.Now().Before(d.expires) {
		state.QR = s.qr
		state.Expires = d.expires.UnixMilli()
		if d.server != nil {
			state.TypedAddress, state.TypedCode = d.server.TypedPairing()
		}
	}
	state.ShutdownIn, state.ShutdownWait = d.remoteMedia.shutdownIn().Milliseconds(), d.remoteMedia.shutdownWait()
	remotePhones := make(map[string]studioRemotePhone)
	if d.server != nil {
		state.Origin = d.server.Origin()
		if u, err := url.Parse(state.Origin); err == nil {
			state.Port = u.Port()
		}
		receivers := make(map[uint64]bool)
		for _, device := range d.server.OnlineRecipients() {
			receivers[device.ID] = true
		}
		for _, device := range d.server.Devices() {
			info, ok := d.server.DeviceConnection(device.ID)
			if !ok {
				continue
			}
			phone := studioDevice{ID: device.ID, Name: device.Name(d.english), Online: info.Online, Model: d.text("Phiên tạm thời", "Temporary session"), Profile: d.text("Tùy chỉnh", "Custom")}
			phone.CanReceive = receivers[device.ID]
			phone.Pointer, phone.Media, phone.Launch = info.Access.Has(receiver.UsePointer), info.Access.Has(receiver.UseMedia), info.Access.Has(receiver.OpenApps)
			if info.Remembered {
				phone.Model = d.text("Đã ghi nhớ", "Remembered")
			}
			if info.Access == receiver.FullAccess {
				phone.Profile = d.text("Đầy đủ", "Full access")
			} else if name := d.profileName(info.Access); name != "" {
				phone.Profile = name
			} else if info.Access == 0 {
				phone.Profile = d.text("Tạm khóa", "Paused")
			}
			mins := max(0, int(time.Until(info.Expires).Minutes()))
			phone.Expires = fmt.Sprintf("%d:%02d", mins/60, mins%60)
			state.Phones = append(state.Phones, phone)
			key := remoteDeviceKey(device.ID, info.RememberedKey)
			remotePhones[key] = studioRemotePhone{Key: key, Name: phone.Name, ID: phone.ID, Online: phone.Online,
				Pointer: phone.Pointer, Media: phone.Media, Apps: phone.Launch, Expires: phone.Expires, RemoteControlStatus: info.Control}
		}
	}
	state.Remote = s.remoteState(remotePhones)
	s.desktopState(&state)
	s.post(state)
}

func (s *studioView) post(state studioState) {
	payload, err := json.Marshal(state)
	if err != nil || string(payload) == s.previous {
		return
	}
	if s.browser.PostWebMessageAsString(string(payload)) == nil {
		s.previous = string(payload)
		if state.iconRevision != 0 {
			s.iconsPosted = state.iconRevision
		}
		if state.Jump != "" {
			s.jump = ""
		}
	}
}

func (s *studioView) setCode(png []byte) {
	s.qr = base64.StdEncoding.EncodeToString(png)
}
