package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"stathop/internal/overview"
	"stathop/internal/userdata"
)

type desktopOverview struct {
	additionalAI                                                                            []*additionalAIMonitor
	utilities                                                                               studioUtilities
	vpsFleet                                                                                overviewVPSFleet
	vps                                                                                     overviewVPSView
	host                                                                                    overviewHostView
	busy, codexAttempt                                                                      bool
	codexRefresh, codexUsage, claudeUsage, claudeToggle, claudeCopy, claudeLaunch, pinsSave *walk.PushButton
	heading, clock, phone, codex, claude, apps, appsTitle                                   *walk.TextLabel
	pinsEdit                                                                                *walk.LineEdit
	pins                                                                                    []string
	running                                                                                 map[string]bool
	codexData                                                                               overview.Codex
	codexChecked                                                                            time.Time
	collector                                                                               *overview.ClaudeCollector
	ctx                                                                                     context.Context
	phoneDashboardState
}

func (d *desktop) overviewWidgets() declarative.Widget {
	o := &d.dashboard.overview
	card := func(title string, body **walk.TextLabel, children ...declarative.Widget) declarative.Widget {
		var bodyWidgets = []declarative.Widget{
			declarative.Label{Text: title, Font: declarative.Font{Family: "Segoe UI", PointSize: 13, Bold: true}},
			desktopText(body, 10, desktopInk, false),
		}
		return declarative.Composite{Background: declarative.SolidColorBrush{Color: desktopWhite},
			Layout: declarative.VBox{Margins: desktopMargins(12), Spacing: 7}, Children: append(bodyWidgets, children...)}
	}
	row := func(children ...declarative.Widget) declarative.Widget {
		return declarative.Composite{Layout: declarative.Flow{MarginsZero: true, Spacing: 6}, Children: children}
	}
	return declarative.Composite{Layout: declarative.VBox{Margins: desktopMargins(16), Spacing: 10},
		Children: []declarative.Widget{
			desktopText(&o.heading, 21, desktopInk, true),
			desktopText(&o.clock, 22, desktopBlue, true),
			desktopText(&o.phone, 10, desktopMuted, false),
			d.overviewHostWidgets(),
			d.overviewVPSWidgets(),
			card("Codex", &o.codex, row(
				declarative.PushButton{AssignTo: &o.codexRefresh, OnClicked: d.refreshOverviewCodex},
				declarative.PushButton{AssignTo: &o.codexUsage, OnClicked: func() { d.openOverviewLink("https://chatgpt.com/codex/settings/usage") }})),
			card("Claude Code", &o.claude, row(
				declarative.PushButton{AssignTo: &o.claudeToggle, OnClicked: d.toggleOverviewClaude},
				declarative.PushButton{AssignTo: &o.claudeCopy, OnClicked: d.copyOverviewClaude, Visible: false},
				declarative.PushButton{AssignTo: &o.claudeLaunch, OnClicked: d.openOverviewClaudeCLI},
				declarative.PushButton{AssignTo: &o.claudeUsage, OnClicked: func() { d.openOverviewLink("https://claude.ai/settings/usage") }})),
			desktopText(&o.appsTitle, 13, desktopInk, true),
			desktopText(&o.apps, 10, desktopInk, false),
			declarative.LineEdit{AssignTo: &o.pinsEdit, MaxLength: 240},
			row(declarative.PushButton{AssignTo: &o.pinsSave, OnClicked: d.saveOverviewPins}),
			declarative.VSpacer{},
		}}
}

func overviewPinsPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "overview-pins.txt")
	}
	return ""
}
func parseOverviewPins(s string) []string {
	var pins = []string{}
	seen := map[string]bool{}
	for _, raw := range strings.Split(s, ",") {
		name := strings.TrimSpace(raw)
		if len(name) < 5 || len(name) > 64 || strings.ContainsAny(name, "<>:\"/\\|?*\x00\r\n") || !strings.HasSuffix(strings.ToLower(name), ".exe") {
			continue
		}
		key := strings.ToLower(name)
		if !seen[key] && len(pins) < 8 {
			seen[key] = true
			pins = append(pins, name)
		}
	}
	return pins
}
func (d *desktop) saveOverviewPins() {
	o := &d.dashboard.overview
	pins := parseOverviewPins(o.pinsEdit.Text())
	if len(pins) == 0 && strings.TrimSpace(o.pinsEdit.Text()) != "" {
		d.setStatus("Nhập tên tệp .exe, cách nhau bằng dấu phẩy.", "Enter executable names ending in .exe, separated by commas.")
		return
	}
	path := overviewPinsPath()
	if path == "" || os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, []byte(strings.Join(pins, ", ")), 0600) != nil {
		d.setStatus("Không lưu được danh sách ứng dụng.", "Could not save your app list.")
		return
	}
	o.pins = pins
	o.pinsEdit.SetText(strings.Join(pins, ", "))
	d.setStatus("", "")
	d.renderOverview()
}

func (d *desktop) openOverviewLink(url string) {
	if err := windows.ShellExecute(windows.Handle(d.window.Handle()), windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(url), nil, nil, win.SW_SHOWNORMAL); err != nil {
		d.setStatus("Không mở được trang Usage.", "Could not open the usage page.")
	}
}
func (d *desktop) refreshOverviewCodex() {
	o := &d.dashboard.overview
	if o.busy || o.ctx == nil {
		return
	}
	o.busy = true
	o.codexChecked = time.Now()
	d.renderOverview()
	go func(ctx context.Context) {
		var data overview.Codex
		path, err := overview.LocateCodex()
		if err == nil {
			data, err = overview.ReadCodex(ctx, path)
		}
		d.onUI(func() {
			o.busy = false
			o.codexAttempt = true
			if err == nil {
				o.codexData = data
			}
			finished := time.Now()
			d.recordSourceRead("codex", err == nil, finished)
			d.publishPhoneDashboard(finished, o.supplementalAI)
			d.renderOverview()
			d.studio.refresh()
		})
	}(o.ctx)
}
func (d *desktop) toggleOverviewClaude() {
	o := &d.dashboard.overview
	if o.collector != nil {
		o.collector.Close()
		o.collector = nil
	} else {
		c, err := overview.NewClaudeCollector()
		if err != nil {
			d.setStatus("Không mở được bộ nhận số liệu cục bộ.", "Could not start the local metrics receiver.")
			return
		}
		o.collector = c
	}
	d.renderOverview()
}
func (d *desktop) openOverviewClaudeCLI() {
	o := &d.dashboard.overview
	dialog := walk.FileDialog{Title: d.text("Chọn thư mục làm việc cho Claude Code", "Choose a Claude Code working folder")}
	if ok, err := dialog.ShowBrowseFolder(d.window); err != nil || !ok {
		return
	}
	newCollector := o.collector == nil
	if newCollector {
		d.toggleOverviewClaude()
	}
	if o.collector == nil {
		return
	}
	if err := launchOverviewClaude(o.collector.URL, dialog.FilePath); err != nil {
		if newCollector {
			d.toggleOverviewClaude()
		}
		d.setStatus("Không mở được Claude CLI theo dõi. Kiểm tra cài đặt CLI hoặc cấu hình telemetry đã có.",
			"Could not open monitored Claude CLI. Check the CLI or existing telemetry configuration.")
		return
	}
	d.setStatus("Đã mở phiên Claude CLI riêng; số liệu thường về mỗi 15 giây sau khi có hoạt động.",
		"Separate Claude CLI opened; metrics normally arrive every 15 seconds after activity.")
}

func (d *desktop) copyOverviewClaude() {
	c := d.dashboard.overview.collector
	if c == nil {
		return
	}
	snippet := strings.Join([]string{
		"$env:CLAUDE_CODE_ENABLE_TELEMETRY='1'",
		"$env:OTEL_METRICS_EXPORTER='otlp'", "$env:OTEL_LOGS_EXPORTER='none'",
		"$env:OTEL_TRACES_EXPORTER='none'",
		"$env:OTEL_EXPORTER_OTLP_METRICS_PROTOCOL='http/json'",
		"$env:OTEL_EXPORTER_OTLP_METRICS_ENDPOINT='" + c.URL + "'",
		"$env:OTEL_METRIC_EXPORT_INTERVAL='15000'", "claude",
	}, "\r\n")
	if walk.Clipboard().SetText(snippet) == nil {
		d.setStatus("Đã sao chép. Dán vào một cửa sổ PowerShell mới nếu muốn theo dõi phiên Claude Code CLI đó.",
			"Copied. Paste into a new PowerShell window to monitor that Claude Code CLI session.")
	}
}

func (d *desktop) setupOverview(ctx context.Context) {
	o := &d.dashboard.overview
	o.ctx = ctx
	o.phoneOS = overview.WindowsDashboardOS()
	o.host.settings = readOverviewHostSettings(overviewHostPath())
	o.host.sampleSeconds.Store(int32(o.host.settings.SampleSeconds))
	o.utilities.settings = readUtilitySettings(utilitySettingsPath())
	o.additionalAI = loadAdditionalAI(additionalAIPath())
	o.weatherPlace = readWeatherPlace(weatherPlacePath())
	d.setupOverviewVPS()
	go o.market.Run(ctx)
	d.publishPhoneDashboard(time.Now(), overview.PhoneAI{})
	o.pins = []string{"Code.exe", "Docker Desktop.exe", "Zalo.exe"}
	if path := overviewPinsPath(); path != "" {
		if b, err := os.ReadFile(path); err == nil && len(b) <= 1024 {
			o.pins = parseOverviewPins(string(b))
		}
	}
	o.pinsEdit.SetText(strings.Join(o.pins, ", "))
	d.renderOverviewLanguage()
	d.renderOverview()
	d.refreshOverviewVPS()
	d.studio.alerts.load()
	if err := d.agenda.load(agendaPath()); err != nil {
		d.logger().Error("agenda not loaded", "error", err)
	}
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var studioSources, alertHost atomic.Bool
		var sampler overview.HostSampler
		var nextHostSample int
		var ai overview.PhoneAI
		aiPath := overview.PhoneAIPath()
		for i := 0; ; i++ {
			desktopActive := studioSources.Load()
			now := time.Now()
			phoneActive := desktopActive || now.Sub(time.Unix(o.phoneSeen.Load(), 0)) < 15*time.Second
			var running map[string]bool
			var host overview.HostSnapshot
			processSample := desktopActive && i%5 == 0
			if processSample {
				running, _ = overview.Processes()
			}
			if phoneActive || alertHost.Load() {
				requested := o.host.sampleRequested.Swap(false)
				if i >= nextHostSample || requested {
					host = sampler.Read()
					nextHostSample = i + int(o.host.sampleSeconds.Load())
				}
			} else {
				sampler = overview.HostSampler{}
				nextHostSample = i + 1
			}
			if phoneActive && i%2 == 0 {
				ai = overview.ReadPhoneAI(aiPath, now)
			}
			supplemental := ai
			d.onUI(func() {
				studioSources.Store(d.studio.sourceCheck.pending("") ||
					d.studio.ready && d.window.Visible() && (d.studio.page == "sources" || d.studio.page == "setup" || d.studio.page == "layout"))
				alertHost.Store(d.studio.alerts.needs(overview.AlertDisk))
				if processSample {
					o.running = running
				}
				if !host.At.IsZero() {
					o.host.current = host
				}
				if !phoneActive && (d.studio.alerts.needs(overview.AlertVPSCPU) || d.studio.alerts.needs(overview.AlertVPSUnavailable) || d.studio.alerts.needs(overview.AlertVPSService)) {
					d.refreshVPSForAlerts()
				}
				d.refreshAlertSources(now, phoneActive)
				d.tickAlerts(time.Now())
				d.tickAgenda(now, phoneActive)
				d.tickBackup(now)
				d.tickLock()
				if d.window.Visible() && d.studio.page == "alerts" {
					d.studio.refresh()
				}
				if phoneActive {
					d.refreshOverviewVPS()
					d.refreshClaudePhoneAI(now, false)
					d.refreshTokenLogs(now, false)
					d.refreshAntigravityPhoneAI(now, false)
					if now.Sub(o.codexChecked) >= time.Minute {
						d.refreshOverviewCodex()
					}
				}
				if phoneActive {
					d.refreshPhoneDashboard()
					d.refreshAdditionalAI("all", now, false)
					d.publishPhoneDashboard(now, supplemental)
					d.finishComputerCheck(now)
					if desktopActive {
						if d.studio.page == "sources" && d.window.Visible() {
							d.refreshUtilitySources("github-ci", now, false)
						}
						d.studio.refresh()
					}
				}
			})
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

func (d *desktop) renderOverviewLanguage() {
	o := &d.dashboard.overview
	o.heading.SetText(d.text("Tổng quan", "Overview"))
	o.codexRefresh.SetText(d.text("Làm mới ngay", "Refresh now"))
	o.codexUsage.SetText(d.text("Mở trang Usage", "Open Usage"))
	o.claudeUsage.SetText(d.text("Mở trang Usage", "Open Usage"))
	o.claudeCopy.SetText(d.text("Sao chép lệnh PowerShell", "Copy PowerShell setup"))
	o.claudeLaunch.SetText(d.text("Mở Claude Code có theo dõi", "Open monitored Claude Code"))
	o.appsTitle.SetText(d.text("Ứng dụng Windows đang theo dõi", "Pinned Windows apps"))
	o.pinsSave.SetText(d.text("Lưu danh sách .exe", "Save .exe list"))
	d.renderOverviewVPSLanguage()
	d.renderOverview()
}
func (d *desktop) renderOverview() {
	o := &d.dashboard.overview
	if o.clock == nil {
		return
	}
	now := time.Now()
	d.renderOverviewHost(now)
	d.renderOverviewVPS(now)
	o.clock.SetText(now.Format("15:04:05  ·  02/01/2006"))
	n := 0
	if d.server != nil {
		n = len(d.server.Devices())
	}
	if n == 0 {
		o.phone.SetText(d.text("Điện thoại: Chưa kết nối", "Phone: Not connected"))
	} else {
		o.phone.SetText(fmt.Sprintf(d.text("Đã kết nối %d điện thoại", "%d phone(s) connected"), n))
	}
	var lines []string
	data := o.codexData
	switch {
	case o.busy && data.Updated.IsZero():
		lines = append(lines, d.text("Đang đọc từ Codex CLI…", "Reading via Codex CLI…"))
	case data.Updated.IsZero() && o.codexAttempt:
		lines = append(lines, d.text("Không có số liệu từ Codex CLI. Hãy kiểm tra đăng nhập hoặc mở Usage.", "No Codex CLI data. Check sign-in or open Usage."))
	case data.Updated.IsZero():
		lines = append(lines, d.text("Chưa lấy dữ liệu tài khoản. Bấm Làm mới ngay.", "No account data yet. Select Refresh now."))
	default:
		for _, l := range []*overview.Limit{data.Primary, data.Secondary} {
			if l == nil || l.Used == nil {
				continue
			}
			period := fmt.Sprintf(d.text("%d phút", "%d min"), l.Minutes)
			if l.Minutes >= 60 && l.Minutes%60 == 0 {
				period = fmt.Sprintf(d.text("%d giờ", "%d hr"), l.Minutes/60)
			}
			if l.Minutes <= 0 {
				period = d.text("Kỳ hạn", "Window")
			}
			value := fmt.Sprintf(d.text("%s: đã dùng %.0f%%", "%s: %.0f%% used"), period, *l.Used)
			if l.Reset > 0 {
				value += d.text(" · Làm mới ", " · Resets ") + time.Unix(l.Reset, 0).Local().Format("02/01 15:04")
			}
			lines = append(lines, value)
		}
		if len(lines) == 0 {
			lines = append(lines, d.text("Không có dữ liệu hạn mức.", "No quota data."))
		}
		if data.Lifetime != nil {
			lines = append(lines, d.text("Token tích lũy tài khoản: ", "Account lifetime tokens: ")+strconv.FormatInt(*data.Lifetime, 10))
		}
		for _, day := range data.Daily {
			if day.StartDate == now.Format("2006-01-02") && day.Tokens != nil {
				lines = append(lines, fmt.Sprintf(d.text("Token theo ngày nguồn (%s): %d", "Source day tokens (%s): %d"), day.StartDate, *day.Tokens))
				break
			}
		}
		if data.Lifetime == nil && len(data.Daily) == 0 {
			lines = append(lines, d.text("Không có số liệu token tài khoản.", "No account token data."))
		}
		lines = append(lines, d.text("Đọc lúc ", "Read at ")+data.Updated.Format("02/01 15:04"))
	}
	o.codex.SetText(strings.Join(lines, "\n"))
	o.codexRefresh.SetEnabled(!o.busy)
	o.claudeCopy.SetVisible(o.collector != nil)
	if o.collector == nil {
		quota := (overview.PhoneAI{}).WithLocalUsage(o.localAI, now).Claude
		if quota.FiveHours != nil || quota.Week != nil {
			var limits []string
			if quota.FiveHours != nil {
				limits = append(limits, fmt.Sprintf(d.text("5 giờ còn %.0f%%", "5-hour limit %.0f%% remaining"), 100-*quota.FiveHours.Used))
			}
			if quota.Week != nil {
				limits = append(limits, fmt.Sprintf(d.text("Tuần còn %.0f%%", "Weekly limit %.0f%% remaining"), 100-*quota.Week.Used))
			}
			o.claude.SetText("Claude Desktop · " + strings.Join(limits, " · "))
		} else {
			o.claude.SetText(d.text("Chưa có hạn mức gần đây. Xem số liệu trên trang Usage.", "No recent quota data. Open Usage for details."))
		}
		o.claudeToggle.SetText(d.text("Bật nhận số liệu CLI", "Enable CLI metrics"))
	} else {
		o.claudeToggle.SetText(d.text("Tắt nhận số liệu", "Stop collection"))
		m := o.collector.Stats()
		if m.Updated.IsZero() {
			o.claude.SetText(d.text("Đang chờ phiên Claude Code CLI đã cấu hình. Hạn mức gói xem riêng trên Usage.", "Waiting for an opted-in Claude Code CLI session. Plan limits are on Usage."))
		} else {
			value := func(has bool, n int64) string {
				if !has {
					return "–"
				}
				return strconv.FormatInt(n, 10)
			}
			o.claude.SetText(fmt.Sprintf(d.text("Từ lúc bật trên máy này: %s phiên · Vào %s · Ra %s\nCache đọc %s · Cache ghi %s · Nhận lúc %s\nHạn mức gói xem riêng trên Usage.",
				"This PC since enabled: %s sessions · Input %s · Output %s\nCache read %s · Cache write %s · Received %s\nPlan quota is separate on Usage."),
				value(m.HasSessions, m.Sessions), value(m.HasInput, m.Input), value(m.HasOutput, m.Output),
				value(m.HasCacheRead, m.CacheRead), value(m.HasCacheWrite, m.CacheWrite), m.Updated.Format("02/01 15:04")))
		}
	}
	lines = nil
	for _, p := range o.pins {
		status := d.text("Không rõ", "Unknown")
		if o.running != nil {
			status = d.text("Đã tắt", "Not running")
			if o.running[strings.ToLower(p)] {
				status = d.text("Đang chạy", "Running")
			}
		}
		lines = append(lines, p+"  ·  "+status)
	}
	if len(lines) == 0 {
		lines = append(lines, d.text("Chưa ghim ứng dụng.", "No pinned apps."))
	}
	o.apps.SetText(strings.Join(lines, "\n"))
}
