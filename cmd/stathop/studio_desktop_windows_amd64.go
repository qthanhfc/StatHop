package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	"stathop/internal/overview"
	"stathop/internal/translation"
	"stathop/internal/updates"
)

// Only the local, embedded Windows view receives the fields below.
type studioSession struct {
	sourceCheck                          studioSourceCheck
	inboxAction, settingsAction          *walk.Action
	feedback, jump                       string
	checking                             bool
	vpsCheck, saved                      uint64
	vpsResult, vpsResultTarget, savedVPS string
	vpsKeepDraft                         bool
	received                             *studioFile
	sourcePhone                          uint64
	sourceMediaRead                      time.Time
	sourceMediaBusy                      bool
	sourceMediaTrack                     windowsMediaTrack
	utilityNotice                        string
	utilitySaved                         uint64
	weatherSearch                        studioWeatherSearch
	weatherNotice                        string
	weatherSaved                         uint64
	aiSaved, aiFileRevision              uint64
	aiNotice, aiFile                     string
	marketSearch                         studioMarketSearch
	marketNotice                         string
}
type studioDesktop struct {
	Alerts                                                              *alertStudio       `json:",omitempty"`
	Settings                                                            *studioSettings    `json:",omitempty"`
	Layout                                                              *studioLayoutState `json:",omitempty"`
	Jump, Feedback                                                      string
	AppIDs                                                              []string
	Networks                                                            []studioOption
	Network                                                             int
	Tailnet, IP, CanChangeAddress, Checking, UpdateAvailable, Extension bool
	UpdateInstall, Updating, UpdateProblem, UpdateBlocked               bool
	UpdateVersion                                                       string
	UpdatePercent                                                       int
	UpdateText                                                          string
	Folder                                                              string
	Outputs                                                             []studioOption
	Output, OutputHint                                                  string
	Files                                                               []studioFile
	Received                                                            *studioFile `json:",omitempty"`
	Sending, Copying                                                    bool
	Sources                                                             *studioSources
}
type studioOption struct {
	Code, Label string
	Disabled    bool
}
type studioVPSServer struct {
	ID       string
	Settings overviewVPSSettings
	Sample   overview.PhoneVPS
	Busy     bool
	Problem  string
}

type studioSources struct {
	Health, CheckResults                []studioSourceEntry
	CheckScope                          string
	CheckBusy                           bool
	Servers                             []studioVPSServer
	ResultTarget, SavedVPS, ConfigError string
	Testing, ClaudeCLI, KeepVPSDraft    bool
	ReadingAI                           map[string]bool
	Result, Problem                     string
	Saved, Revision                     uint64
	Pins                                []string
	Running                             map[string]bool
	Phone                               *studioSourcePhone `json:",omitempty"`
	PC                                  *studioSourcePC    `json:",omitempty"`
	Sensors                             studioSensorReaders
	WeatherUpdated                      time.Time              `json:",omitzero"`
	WeatherPlace                        *overview.WeatherPlace `json:",omitempty"`
	WeatherSearch                       *studioWeatherSearch   `json:",omitempty"`
	WeatherNotice                       string
	WeatherSaved                        uint64
	WeatherBusy                         bool
	Calendar, GitHub                    *studioUtilityView `json:",omitempty"`
	UtilityNotice                       string
	UtilitySaved                        uint64
	AdditionalAI                        []studioAIProvider `json:",omitempty"`
	AISaved, AIFileRevision             uint64
	AINotice, AIFile                    string
	Market                              *studioMarket `json:",omitempty"`
}

type studioSensorReaders struct {
	GPU, Temperature, Fan string
}

func (d *desktop) openStudioPage(page string) {
	d.showWindow()
	s := &d.studio
	s.page, s.jump, s.feedback = page, page, ""
	s.refresh()
}

func (s *studioView) desktopState(state *studioState) {
	d := s.owner
	o := &d.dashboard.overview
	state.Jump, state.Feedback = s.jump, s.feedback
	if s.page == "alerts" {
		state.Alerts = &alertStudio{alertFile: s.alerts.file, Targets: d.alertTargets(), EditedID: s.alerts.editedID, EditRevision: s.alerts.editRevision}
		available := map[string]bool{}
		now := time.Now()
		for _, rule := range s.alerts.file.Rules {
			if rule.Kind == overview.AlertAIReset {
				_, limit, _ := d.alertLimit(now, rule)
				available[rule.ID] = limit != nil && limit.Reset > 0
			} else {
				sample, maxAge := d.alertSample(now, rule)
				available[rule.ID] = !sample.At.IsZero() && !sample.At.After(now) && now.Sub(sample.At) <= maxAge
			}
		}
		state.Alerts.Available = available
		if s.alerts.problem {
			state.Alerts.Problem = "ALERT_STORAGE"
		}
	}
	if s.page == "layout" {
		state.Layout = s.layoutState()
	}
	if s.received != nil && time.Since(time.UnixMilli(s.received.When)) >= 12*time.Second {
		s.received = nil
	}
	state.Received = s.received
	if s.page == "settings" {
		state.Extension = bundledYouTubeExtension()
		state.Settings = d.settingsState()
	}
	state.Network = -1
	if d.networkChoice != nil {
		state.Network = d.networkChoice.CurrentIndex()
	}
	state.Tailnet = state.Network >= 0 && state.Network < len(d.networks) && d.networks[state.Network].Tailnet
	for _, n := range d.networks {
		state.Networks = append(state.Networks, studioOption{Code: n.IP.String(), Label: n.Name + " · " + n.IP.String()})
	}
	if d.remembered != nil {
		_, state.IP = d.remembered.Endpoint()
		state.CanChangeAddress = true
	}
	state.UpdateAvailable = d.updateView.state.State == updates.Available
	state.Checking = s.checking || d.updateView.state.State == updates.Checking
	if d.updateView.status != nil {
		state.UpdateText = d.updateView.status.Text()
	}
	if state.UpdateAvailable {
		state.UpdateText = d.updateMessage()
		view := &d.updateView
		state.UpdateInstall, state.Updating = view.state.Package != nil, view.installing
		state.UpdateVersion, state.UpdatePercent = view.state.LatestVersion, view.percent
		state.UpdateProblem, state.UpdateBlocked = view.problem != "", view.problem != "" && view.blocked
	}
	if d.images != nil {
		state.Folder = d.images.Folder().Path
	}
	if s.page == "inbox" || s.page == "settings" {
		status := d.output.Status()
		state.Output = string(status.Selected)
		state.Outputs = []studioOption{{Code: string(translation.Original), Label: d.text("Giữ nguyên", "Original")}}
		for _, v := range status.Options {
			state.Outputs = append(state.Outputs, studioOption{string(v.Code), v.Label(d.english), v.Unavailable})
		}
		if d.outputHint != nil {
			state.OutputHint = d.outputHint.Text()
		}
	}
	if s.page == "inbox" {
		state.Files = d.studioFiles()
		state.Sending, state.Copying = d.transfer.sending, d.transfer.incoming.busy
	}
	if d.server != nil && (s.page != "sources" || !d.window.Visible()) {
		d.server.WatchPhoneLatency(0)
	}
	if s.page == "sources" || s.page == "setup" {
		src := &studioSources{Testing: s.vpsCheck != 0, Saved: s.saved, SavedVPS: s.savedVPS,
			Result: s.vpsResult, ResultTarget: s.vpsResultTarget, Revision: o.vpsFleet.revision,
			ClaudeCLI: o.collector != nil, KeepVPSDraft: s.vpsKeepDraft, Pins: o.pins,
			ReadingAI: map[string]bool{"claude": o.claudeRead.busy, "codex": o.busy, "antigravity": o.antigravityRead.busy},
			Health:    d.sourceHealth(time.Now()), CheckResults: s.sourceCheck.Results,
			CheckScope: s.sourceCheck.Scope, CheckBusy: s.sourceCheck.pending("")}
		if s.page == "sources" {
			src.AdditionalAI = d.additionalAIViews(time.Now())
			src.AISaved, src.AIFileRevision, src.AINotice, src.AIFile = s.aiSaved, s.aiFileRevision, s.aiNotice, s.aiFile
			src.PC = d.sourcePCState()
			src.Market = s.marketState()
			calendar, github := d.utilityViews(time.Now())
			src.Calendar, src.GitHub = &calendar, &github
			src.UtilityNotice, src.UtilitySaved = s.utilityNotice, s.utilitySaved
			src.Phone = s.sourcePhoneState(state.Phones)
			src.WeatherPlace, src.WeatherSearch = &o.weatherPlace, &s.weatherSearch
			src.WeatherNotice, src.WeatherSaved, src.WeatherBusy = s.weatherNotice, s.weatherSaved, o.weatherCancel != nil
			if o.weather != nil {
				src.WeatherUpdated = o.weather.Updated
			}
			if state.Snapshot != nil {
				host := state.Snapshot.Host
				src.Sensors = studioSensorReaders{host.GPUReader, host.TemperatureReader, host.FanReader}
			}
			now := time.Now()
			add := func(id string, v *overviewVPSMonitor) {
				server := studioVPSServer{ID: id, Settings: v.settings, Sample: v.snapshot(id, now), Busy: v.cancel != nil}
				if v.lastError != nil {
					server.Problem = d.overviewVPSConnectionError(v.settings.Connection, v.lastError)
				}
				src.Servers = append(src.Servers, server)
			}
			o.visitVPS(add)
			if o.vpsFleet.loadErr != nil {
				src.ConfigError = d.text("Không đọc được danh sách VPS đã lưu trên PC.", "The saved VPS list on this PC could not be read.")
			}
		}
		if o.running != nil {
			src.Running = map[string]bool{}
			for _, p := range o.pins {
				src.Running[p] = o.running[strings.ToLower(p)]
			}
		}
		state.Sources = src
	}
}

func (s *studioView) desktopAction(r studioAction) bool {
	d := s.owner
	o := &d.dashboard.overview
	switch r.Action {
	case "alert-save", "alert-quiet", "alert-toggle", "alert-delete", "alert-test":
		if s.page == "alerts" {
			s.editAlert(r)
		}
	case "ai-source-save", "ai-source-remove", "ai-source-file":
		if s.page == "sources" {
			s.editAdditionalAI(r)
		}
	case "weather-search", "weather-save", "weather-default":
		if s.page == "sources" {
			s.weatherAction(r)
		}
	case "market-switch", "market-colors", "market-top", "market-up", "market-down", "market-remove", "market-add", "market-search":
		if s.page == "sources" {
			s.marketAction(r)
		}
	case "calendar-file", "calendar-link", "calendar-remove", "github-ci-save", "github-ci-remove":
		if s.page == "sources" {
			s.editUtility(r)
		}
	case "github-ci-run":
		if s.page == "sources" {
			s.openGitHubRun(r.Value)
		}
	case "source-pc":
		if s.page == "sources" {
			s.saveSourcePC(r.Key, r.Value)
		}
	case "source-phone":
		if s.page == "sources" {
			if r.ID != s.sourcePhone {
				s.sourceMediaRead = time.Time{}
				s.sourceMediaTrack = windowsMediaTrack{}
			}
			s.sourcePhone = r.ID
		}
	case "layout-save", "layout-backup", "layout-apply":
		if s.page == "layout" {
			s.editLayout(r.Action, r.Layout)
		}
	case "startup":
		if d.startupAction != nil && (r.Value == "on" || r.Value == "off") {
			d.refreshStartupAction()
			if enable := r.Value == "on"; enable != d.startupAction.Checked() {
				if d.startupAction.SetChecked(enable) == nil {
					d.toggleStartup()
				}
			}
		}
	case "language":
		if r.Value == "vi" || r.Value == "en" {
			d.english = r.Value == "en"
			d.applyLanguage()
			d.savePreferences()
		}
	case "cancel-shutdown":
		if !d.remoteMedia.cancelShutdown() {
			s.feedback = d.text("Chưa hủy được lệnh tắt máy. Hãy thử lại ngay.", "Could not cancel the shutdown. Try again now.")
		}
	case "start-menu":
		d.addToStartMenu()
	case "security":
		d.securitySettings()
	case "address":
		d.switchPairingAddress()
	case "network":
		if d.refreshing || d.server != nil && d.server.HasDevices() {
			return true
		}
		for i, n := range d.networks {
			if r.Value == n.IP.String() && d.networkChoice.CurrentIndex() != i {
				d.networkChoice.SetCurrentIndex(i)
				break
			}
		}
	case "dns":
		d.adBlockSettings(d.window)
	case "wifi":
		d.wifiDNSSettings(d.window)
	case "youtube":
		if bundledYouTubeExtension() {
			d.youtubeExtensionSettings(d.window)
		}
	case "limits":
		d.storageSettings(d.window)
	case "folder":
		d.chooseImageFolder()
	case "option":
		if s.page == "settings" && !d.setOption(r.Key, r.Value) {
			s.feedback = d.text("Lựa chọn này không hợp lệ.", "This choice is not valid.")
		}
	case "lock":
		if s.page == "settings" {
			d.changeLock(r.Value)
		}
	case "backup-now":
		d.backupAction()
	case "backup-folder":
		d.chooseBackupDir()
	case "backup-open":
		d.openBackupDir()
	case "config-export":
		d.exportConfigFile()
	case "config-import":
		d.importConfigFile()
	case "open-logs":
		d.openLogFolder()
	case "open-folder":
		d.openReceivingFolder()
	case "output":
		if !d.output.Select(translation.Language(r.Value)) {
			s.feedback = d.text("Ngôn ngữ chưa sẵn sàng.", "This language is unavailable.")
		} else {
			s.feedback = ""
			d.savePreferences()
		}
		d.refreshOutputChoices()
	case "updates":
		d.checkUpdatesNow()
	case "install-update":
		d.installUpdate()
	case "changes":
		d.openUpdateURL(d.updateView.state.ReleaseURL)
	case "download":
		d.openUpdateURL(d.updateView.state.DownloadURL)
	case "vmass":
		d.openOverviewLink("https://monitor.vmass.vn/")
	case "claude-usage":
		d.openOverviewLink("https://claude.ai/settings/usage")
	case "codex-usage":
		d.openOverviewLink("https://chatgpt.com/codex/settings/usage")
	case "claude-toggle":
		d.toggleOverviewClaude()
	case "claude-copy":
		if o.collector != nil {
			d.copyOverviewClaude()
		}
	case "claude-launch":
		if o.collector != nil {
			d.openOverviewClaudeCLI()
		}
	case "check":
		s.startSourceCheck(r.Value)
	case "pins":
		if len(r.Value) <= 240 {
			o.pinsEdit.SetText(r.Value)
			d.saveOverviewPins()
		}
	case "vps-save", "vps-test", "vps-off", "vps-on", "vps-remove":
		s.changeVPS(r)
	case "unpin":
		if d.mediaApps == nil {
			return true
		}
		d.mediaApps.mu.RLock()
		apps := slices.Clone(d.mediaApps.selected)
		d.mediaApps.mu.RUnlock()
		for i, app := range apps {
			if app.id() != r.Key {
				continue
			}
			if walk.MsgBox(d.window, "StatHop", d.text("Gỡ "+app.Name+" khỏi Mở nhanh trên điện thoại?", "Remove "+app.Name+" from quick launch on the phone?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
				if d.mediaApps.save(slices.Delete(apps, i, i+1)) != nil {
					s.feedback = d.text("Không lưu được danh sách ứng dụng.", "Could not save the app list.")
				} else {
					s.feedback = ""
				}
			}
			break
		}
	case "pick", "drop", "resend", "locate", "save-copy", "copy-file", "open-file", "revoke":
		if s.page == "inbox" {
			s.fileAction(r)
		}
	case "locate-receipt":
		if s.received != nil && s.received.Key == r.Key && time.Since(time.UnixMilli(s.received.When)) < 12*time.Second {
			r.Action = "locate"
			s.fileAction(r)
			s.received = nil
		}
	case "dismiss":
		s.feedback = ""
	default:
		return false
	}
	return true
}

// Test and save validate the exact same set of options, including SSH aliases.
// The check does not publish a sample or replace the active connection.
type studioServerForm struct {
	Host, User, SSHPort, PrometheusHost, PrometheusPort, LocalPort, Mount string
	Nginx, Postgres, Redis, TLSHost                                       string
	Label                                                                 string
	Local                                                                 bool
}

func (f studioServerForm) connection() (overview.VPSConnection, error) {
	return f.parseConnection(false)
}

func (f studioServerForm) parseConnection(english bool) (overview.VPSConnection, error) {
	invalid := func(vi, en string) error {
		if english {
			return errors.New(en)
		}
		return errors.New(vi)
	}
	var c overview.VPSConnection
	var err error
	c.Mount, err = overview.ParseVPSMount(f.Mount)
	if err != nil {
		return c, invalid("Điểm gắn ổ đĩa không hợp lệ.", "Invalid mount point.")
	}
	if f.Local {
		c.LocalPort, err = overview.ParseVPSTunnelPort(f.LocalPort)
		if err != nil {
			return c, invalid("Nhập cổng chuyển tiếp từ 1024 đến 65535.", "Enter a forwarded port from 1024 to 65535.")
		}
		return c, nil
	}
	target := strings.TrimSpace(f.Host)
	if user := strings.TrimSpace(f.User); user != "" {
		target = user + "@" + target
	}
	c.SSHHost, err = overview.ParseVPSSSHHost(target)
	if err != nil {
		return c, invalid("Nhập bí danh SSH hoặc user@host. Chỉ nhập người dùng một lần.", "Enter an SSH alias or user@host. Enter the username only once.")
	}
	c.PrometheusHost, err = overview.ParseVPSPrometheusHost(f.PrometheusHost)
	if err != nil {
		return c, invalid("Địa chỉ Prometheus không hợp lệ.", "Invalid Prometheus address.")
	}
	for _, p := range []struct {
		raw  string
		port *uint16
	}{{f.SSHPort, &c.SSHPort}, {f.PrometheusPort, &c.PrometheusPort}} {
		if raw := strings.TrimSpace(p.raw); raw != "" {
			*p.port, err = overview.ParseVPSPort(raw)
			if err != nil {
				return c, invalid("Nhập cổng từ 1 đến 65535 hoặc để trống.", "Enter a port from 1 to 65535 or leave it blank.")
			}
		}
	}
	c.Checks = overview.VPSChecks{NginxContainer: strings.TrimSpace(f.Nginx), PostgresContainer: strings.TrimSpace(f.Postgres), RedisContainer: strings.TrimSpace(f.Redis), TLSHost: strings.TrimSpace(f.TLSHost)}
	if !c.Valid() {
		return c, invalid("Kiểm tra tên container và tên miền SSL.", "Check the container names and SSL domain.")
	}
	return c, nil
}

func (s *studioView) changeVPS(r studioAction) {
	d := s.owner
	o := &d.dashboard.overview
	fleet := &o.vpsFleet
	if s.page != "sources" || o.ctx == nil || s.vpsCheck != 0 || r.Key != strconv.FormatUint(fleet.revision, 10) {
		return
	}
	id := r.Value
	var monitor *overviewVPSMonitor
	switch id {
	case primaryVPSID:
		monitor = &o.vps.overviewVPSMonitor
	case "":
		// A new server is added only after the user explicitly saves this form.
	default:
		target := fleet.find(id)
		if target == nil {
			return
		}
		monitor = &target.overviewVPSMonitor
	}

	s.vpsResult, s.vpsResultTarget = "", id
	switch r.Action {
	case "vps-off", "vps-on":
		enable := r.Action == "vps-on"
		if monitor == nil || !monitor.settings.Connection.Valid() || monitor.settings.Enabled == enable {
			return
		}
		if !enable && walk.MsgBox(d.window, "StatHop", d.text("Dừng theo dõi VPS này và giữ cấu hình?", "Pause monitoring this VPS and keep its settings?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
		settings := monitor.settings
		settings.Enabled = enable
		message := d.text("Đã dừng theo dõi VPS.", "Monitoring paused.")
		if enable {
			message = d.text("Đã bật lại theo dõi VPS.", "VPS monitoring resumed.")
		}
		s.commitVPS(id, &settings, message, true)
		return
	case "vps-remove":
		if monitor == nil || !monitor.settings.Connection.Valid() ||
			walk.MsgBox(d.window, "StatHop", d.text("Xóa cấu hình VPS này khỏi StatHop?", "Remove this VPS from StatHop?"), walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
			return
		}
		s.commitVPS(id, nil, d.text("Đã xóa cấu hình VPS.", "VPS removed."), false)
		return
	}

	if r.VPS == nil {
		return
	}
	connection, err := r.VPS.parseConnection(d.english)
	if err != nil {
		s.vpsResult = err.Error()
		return
	}
	label := strings.TrimSpace(r.VPS.Label)
	if !validVPSLabel(label) {
		s.vpsResult = d.text("Tên hiển thị cần nằm trên một dòng, tối đa 64 ký tự.", "Enter a display name on one line, up to 64 characters.")
		return
	}
	if r.Action == "vps-test" {
		version := fleet.revision
		s.vpsCheck = version + 1
		s.vpsResult = d.text("Đang kiểm tra kết nối…", "Testing connection…")
		go func() {
			_, err := overview.ReadVPS(o.ctx, connection)
			d.onUI(func() {
				s.vpsCheck = 0
				defer s.refresh()
				if version != fleet.revision {
					s.vpsResult = ""
				} else if err != nil {
					s.vpsResult = d.overviewVPSConnectionError(connection, err)
				} else {
					s.vpsResult = d.text("Kết nối thành công. Chưa lưu thay đổi.", "Connected successfully. Changes have not yet been saved.")
				}
			})
		}()
		return
	}
	settings := overviewVPSSettings{Connection: connection, Label: label, Enabled: true}
	if id == "" && !o.vps.settings.Connection.Valid() {
		id = primaryVPSID
	}
	s.commitVPS(id, &settings, d.text("Đã lưu cấu hình.", "Settings saved."), false)
}

func (s *studioView) commitVPS(id string, settings *overviewVPSSettings, message string, keepDraft bool) {
	d := s.owner
	fleet := &d.dashboard.overview.vpsFleet
	var err error
	if id == primaryVPSID {
		var next overviewVPSSettings
		if settings != nil {
			next = *settings
		}
		err = writeOverviewVPSSettings(overviewVPSPath(), next)
		if err == nil {
			d.applyOverviewVPSSettings(next)
			d.fillOverviewVPS()
		}
	} else {
		id, err = fleet.save(overviewVPSFleetPath(), id, settings)
	}
	if err != nil {
		s.vpsResult = d.text("Không lưu được cấu hình VPS.", "Could not save VPS settings.")
		return
	}
	s.sourceCheck.finish("vps:"+id, "skipped",
		d.text("Cấu hình VPS đã thay đổi trong lúc kiểm tra.", "VPS settings changed during the check."), time.Now())
	d.publishPhoneVPS(time.Now())
	d.refreshOverviewVPS()
	if settings == nil {
		id = primaryVPSID
		if !d.dashboard.overview.vps.settings.Connection.Valid() && len(fleet.extra) > 0 {
			id = fleet.extra[0].id
		}
	}
	s.vpsResult, s.vpsResultTarget, s.savedVPS = message, id, id
	s.vpsKeepDraft = keepDraft
	s.saved++
}
