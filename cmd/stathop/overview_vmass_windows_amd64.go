package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"stathop/internal/locale"
	"stathop/internal/overview"
	"stathop/internal/userdata"
)

type overviewVPSView struct {
	overviewVPSMonitor
	title, body, feedback                     *walk.TextLabel
	hostEdit, localPortEdit, mountEdit        *walk.LineEdit
	sshPortEdit, prometheusPortEdit           *walk.LineEdit
	prometheusHostEdit                        *walk.LineEdit
	nginxEdit, postgresEdit, redisEdit        *walk.LineEdit
	tlsHostEdit                               *walk.LineEdit
	mountLabel, sshPortLabel, prometheusLabel *walk.Label
	prometheusHostLabel                       *walk.Label
	connect, disconnect, options, portal      *walk.PushButton
	advanced, sshOptions                      *walk.Composite
	localMode                                 *walk.CheckBox
	showOptions                               bool
	notice                                    locale.Text
}

func (d *desktop) overviewVPSWidgets() declarative.Widget {
	v := &d.dashboard.overview.vps
	connectOnEnter := func(key walk.Key) {
		if key == walk.KeyReturn {
			d.saveOverviewVPS()
		}
	}
	row := func(children ...declarative.Widget) declarative.Composite {
		return declarative.Composite{Layout: declarative.Flow{MarginsZero: true, Spacing: 6}, Children: children}
	}
	sshOptions := declarative.Composite{
		AssignTo: &v.sshOptions,
		Layout:   declarative.VBox{MarginsZero: true, Spacing: 6},
		Children: []declarative.Widget{
			row(declarative.Label{AssignTo: &v.sshPortLabel},
				declarative.LineEdit{AssignTo: &v.sshPortEdit, MaxLength: 5, MinSize: declarative.Size{Width: 52}}),
			row(declarative.Label{AssignTo: &v.prometheusHostLabel},
				declarative.LineEdit{AssignTo: &v.prometheusHostEdit, MaxLength: 253, MinSize: declarative.Size{Width: 120}},
				declarative.Label{AssignTo: &v.prometheusLabel},
				declarative.LineEdit{AssignTo: &v.prometheusPortEdit, MaxLength: 5, MinSize: declarative.Size{Width: 52}}),
			row(declarative.Label{Text: "nginx"},
				declarative.LineEdit{AssignTo: &v.nginxEdit, MaxLength: 253, MinSize: declarative.Size{Width: 100}},
				declarative.Label{Text: "postgres"},
				declarative.LineEdit{AssignTo: &v.postgresEdit, MaxLength: 253, MinSize: declarative.Size{Width: 100}}),
			row(declarative.Label{Text: "redis"},
				declarative.LineEdit{AssignTo: &v.redisEdit, MaxLength: 253, MinSize: declarative.Size{Width: 100}},
				declarative.Label{Text: "SSL"},
				declarative.LineEdit{AssignTo: &v.tlsHostEdit, MaxLength: 253, MinSize: declarative.Size{Width: 120}}),
		},
	}
	return declarative.Composite{
		Background: declarative.SolidColorBrush{Color: desktopWhite},
		Layout:     declarative.VBox{Margins: desktopMargins(12), Spacing: 7},
		Children: []declarative.Widget{
			desktopText(&v.title, 13, desktopInk, true),
			desktopText(&v.body, 10, desktopInk, false),
			row(
				declarative.LineEdit{AssignTo: &v.hostEdit, CueBanner: "user@host", MaxLength: 254, MinSize: declarative.Size{Width: 160}, OnKeyDown: connectOnEnter},
				declarative.LineEdit{AssignTo: &v.localPortEdit, Visible: false, MaxLength: 5, MinSize: declarative.Size{Width: 80}, OnKeyDown: connectOnEnter},
				declarative.PushButton{AssignTo: &v.connect, OnClicked: d.saveOverviewVPS},
				declarative.PushButton{AssignTo: &v.disconnect, Visible: false, OnClicked: d.disconnectOverviewVPS},
				declarative.PushButton{AssignTo: &v.options, OnClicked: func() {
					v.showOptions = !v.showOptions
					d.renderOverviewVPSOptions()
				}},
			),
			desktopText(&v.feedback, 9, settingsErrorInk, false),
			declarative.Composite{
				AssignTo: &v.advanced, Visible: false,
				Layout: declarative.VBox{MarginsZero: true, Spacing: 6},
				Children: []declarative.Widget{
					declarative.CheckBox{AssignTo: &v.localMode, OnCheckedChanged: d.renderOverviewVPSOptions},
					sshOptions,
					row(declarative.Label{AssignTo: &v.mountLabel},
						declarative.LineEdit{AssignTo: &v.mountEdit, MaxLength: 160, MinSize: declarative.Size{Width: 80}},
						declarative.PushButton{AssignTo: &v.portal, OnClicked: func() { d.openOverviewLink("https://monitor.vmass.vn/") }},
					),
				},
			},
		},
	}
}

type overviewVPSSettings struct {
	Connection overview.VPSConnection `json:"connection"`
	Label      string                 `json:"label,omitempty"`
	Enabled    bool                   `json:"enabled"`
}

func overviewVPSPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "vmass-vps.json")
	}
	return ""
}

func readOverviewVPSSettings(file string) overviewVPSSettings {
	if file == "" {
		return overviewVPSSettings{}
	}
	var settings overviewVPSSettings
	b, err := os.ReadFile(file)
	if err == nil && len(b) <= 4096 && json.Unmarshal(b, &settings) == nil && settings.Connection.Valid() {
		return settings
	}
	if errors.Is(err, os.ErrNotExist) {
		legacy, err := os.ReadFile(filepath.Join(filepath.Dir(file), "vmass-vps-port.txt"))
		if err == nil && len(legacy) <= 180 {
			port, mount, _ := strings.Cut(string(legacy), "\n")
			if p, err := overview.ParseVPSTunnelPort(port); err == nil {
				m, _ := overview.ParseVPSMount(mount)
				return overviewVPSSettings{Enabled: true, Connection: overview.VPSConnection{LocalPort: p, Mount: m}}
			}
		}
	}
	return overviewVPSSettings{}
}

func writeOverviewVPSSettings(file string, settings overviewVPSSettings) error {
	return writeOverviewJSON(file, settings)
}

func writeOverviewJSON(file string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if file == "" {
		return errors.New("overview settings path is unavailable")
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".stathop-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(b)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

func (d *desktop) setupOverviewVPS() {
	d.dashboard.overview.vpsFleet.load(overviewVPSFleetPath())
	d.dashboard.overview.vps.settings = readOverviewVPSSettings(overviewVPSPath())
	d.fillOverviewVPS()
}

func (d *desktop) fillOverviewVPS() {
	v := &d.dashboard.overview.vps
	c := v.settings.Connection
	setPort := func(edit *walk.LineEdit, port uint16) {
		if port == 0 {
			edit.SetText("")
		} else {
			edit.SetText(strconv.Itoa(int(port)))
		}
	}
	v.hostEdit.SetText(c.SSHHost)
	v.prometheusHostEdit.SetText(c.PrometheusHost)
	v.mountEdit.SetText(c.Mount)
	v.nginxEdit.SetText(c.Checks.NginxContainer)
	v.postgresEdit.SetText(c.Checks.PostgresContainer)
	v.redisEdit.SetText(c.Checks.RedisContainer)
	v.tlsHostEdit.SetText(c.Checks.TLSHost)
	setPort(v.localPortEdit, c.LocalPort)
	setPort(v.sshPortEdit, c.SSHPort)
	setPort(v.prometheusPortEdit, c.PrometheusPort)
	v.localMode.SetChecked(c.LocalPort != 0)
	v.disconnect.SetVisible(v.settings.Enabled)
	d.renderOverviewVPSOptions()
}

func (d *desktop) renderOverviewVPSOptions() {
	v := &d.dashboard.overview.vps
	if v.localMode == nil {
		return
	}
	local := v.localMode.Checked()
	v.hostEdit.SetVisible(!local)
	v.localPortEdit.SetVisible(local)
	v.sshOptions.SetVisible(!local)
	v.advanced.SetVisible(v.showOptions)
	v.options.SetText(d.text("Tùy chọn", "Options"))
	if v.showOptions {
		v.options.SetText(d.text("Ẩn tùy chọn", "Hide options"))
	}
}

func (d *desktop) saveOverviewVPS() {
	v := &d.dashboard.overview.vps
	mount, err := overview.ParseVPSMount(v.mountEdit.Text())
	if err != nil {
		d.overviewVPSFeedback("Nhập điểm gắn ổ VPS như / hoặc /data, hoặc để trống.", "Enter a VPS mount such as / or /data, or leave it blank.")
		return
	}
	connection := overview.VPSConnection{Mount: mount}
	if v.localMode.Checked() {
		connection.LocalPort, err = overview.ParseVPSTunnelPort(v.localPortEdit.Text())
		if err != nil {
			d.overviewVPSFeedback("Nhập cổng chuyển tiếp trên PC từ 1024–65535.", "Enter a local tunnel port between 1024 and 65535.")
			return
		}
	} else {
		connection.SSHHost, err = overview.ParseVPSSSHHost(v.hostEdit.Text())
		if err != nil {
			d.overviewVPSFeedback("Nhập user@host hoặc bí danh SSH, ví dụ admin@vps.example.com.", "Enter user@host or an SSH alias, such as admin@vps.example.com.")
			return
		}
		connection.PrometheusHost, err = overview.ParseVPSPrometheusHost(v.prometheusHostEdit.Text())
		if err != nil {
			d.overviewVPSFeedback("Nhập IP hoặc tên máy Prometheus. Để trống để dùng 127.0.0.1.", "Enter a Prometheus IP or hostname, or leave it blank to use 127.0.0.1.")
			return
		}
		connection.Checks = overview.VPSChecks{
			NginxContainer:    strings.TrimSpace(v.nginxEdit.Text()),
			PostgresContainer: strings.TrimSpace(v.postgresEdit.Text()),
			RedisContainer:    strings.TrimSpace(v.redisEdit.Text()),
			TLSHost:           strings.TrimSpace(v.tlsHostEdit.Text()),
		}
		if !connection.Checks.Valid() {
			d.overviewVPSFeedback("Nhập tên container và tên miền SSL, hoặc để trống.", "Enter container names and the TLS hostname, or leave the fields blank.")
			return
		}
		for _, input := range []struct {
			edit *walk.LineEdit
			port *uint16
		}{{v.sshPortEdit, &connection.SSHPort}, {v.prometheusPortEdit, &connection.PrometheusPort}} {
			if raw := strings.TrimSpace(input.edit.Text()); raw != "" {
				*input.port, err = overview.ParseVPSPort(raw)
				if err != nil {
					d.overviewVPSFeedback("Nhập cổng SSH và Prometheus từ 1–65535, hoặc để trống để dùng mặc định.", "Use ports between 1 and 65535, or leave them blank for defaults.")
					return
				}
			}
		}
	}
	settings := overviewVPSSettings{Connection: connection, Label: v.settings.Label, Enabled: true}
	if err := writeOverviewVPSSettings(overviewVPSPath(), settings); err != nil {
		d.overviewVPSFeedback("Không lưu được cấu hình VPS.", "Could not save VPS settings.")
		return
	}
	d.applyOverviewVPSSettings(settings)
	d.refreshOverviewVPS()
}

func (d *desktop) disconnectOverviewVPS() {
	settings := d.dashboard.overview.vps.settings
	settings.Enabled = false
	if err := writeOverviewVPSSettings(overviewVPSPath(), settings); err != nil {
		d.overviewVPSFeedback("Không lưu được trạng thái VPS.", "Could not save the VPS status.")
		return
	}
	d.applyOverviewVPSSettings(settings)
}

func (d *desktop) applyOverviewVPSSettings(settings overviewVPSSettings) {
	v := &d.dashboard.overview.vps
	v.apply(settings)
	d.dashboard.overview.vpsFleet.revision++
	v.notice = locale.Text{}
	if v.disconnect != nil {
		v.disconnect.SetVisible(settings.Enabled)
	}
	now := time.Now()
	d.publishPhoneVPS(now)
	d.renderOverviewVPS(now)
}

func (d *desktop) overviewVPSFeedback(vi, en string) {
	d.dashboard.overview.vps.notice = locale.Text{Vi: vi, En: en}
	d.renderOverviewVPS(time.Now())
}

func (d *desktop) renderOverviewVPSLanguage() {
	v := &d.dashboard.overview.vps
	if v.title == nil {
		return
	}
	showOverviewText(v.title, "VPS")
	v.hostEdit.SetToolTipText(d.text("Điền user@host hoặc bí danh trong cấu hình SSH.", "Enter user@host or a host alias from your SSH config."))
	v.localPortEdit.SetCueBanner(d.text("Cổng PC", "Local port"))
	v.sshPortEdit.SetCueBanner(d.text("Tự động", "Auto"))
	v.prometheusHostEdit.SetCueBanner("127.0.0.1")
	v.prometheusPortEdit.SetCueBanner("9090")
	v.localMode.SetText(d.text("Dùng cổng chuyển tiếp có sẵn trên PC", "Use an existing local tunnel"))
	v.sshPortLabel.SetText(d.text("Cổng SSH", "SSH port"))
	v.prometheusHostLabel.SetText(d.text("Địa chỉ Prometheus", "Prometheus address"))
	v.prometheusLabel.SetText(d.text("Cổng", "Port"))
	v.mountLabel.SetText(d.text("Điểm gắn ổ đĩa", "Disk mount"))
	v.mountEdit.SetCueBanner("/")
	for _, edit := range []*walk.LineEdit{v.nginxEdit, v.postgresEdit, v.redisEdit} {
		edit.SetCueBanner(d.text("Tên container", "Container name"))
	}
	v.tlsHostEdit.SetCueBanner(d.text("Tên miền HTTPS", "HTTPS hostname"))
	v.connect.SetText(d.text("Lưu và kết nối", "Save and connect"))
	v.disconnect.SetText(d.text("Ngắt", "Disconnect"))
	v.portal.SetText("Grafana VMASS")
	d.renderOverviewVPSOptions()
}

func (d *desktop) renderOverviewVPS(now time.Time) {
	v := &d.dashboard.overview.vps
	if v.title == nil {
		return
	}
	showOverviewText(v.feedback, v.notice.In(d.english))
	if visible := v.notice != (locale.Text{}); visible != v.feedback.Visible() {
		v.feedback.SetVisible(visible)
	}
	if !v.settings.Enabled {
		msg := d.text("Nhập user@host hoặc bí danh SSH để kết nối.", "Enter user@host or an SSH alias to connect.")
		if v.localMode.Checked() {
			msg = d.text("Nhập cổng chuyển tiếp trên PC để kết nối.", "Enter your existing local tunnel port to connect.")
		}
		showOverviewText(v.body, msg)
		return
	}
	connection := v.settings.Connection
	endpoint := connection.SSHHost
	if connection.LocalPort != 0 {
		endpoint = fmt.Sprintf("127.0.0.1:%d", connection.LocalPort)
	}
	if v.data.Updated.IsZero() {
		msg := d.text("Đang kết nối đến ", "Connecting to ") + endpoint + "…"
		if v.lastError != nil {
			msg = d.overviewVPSConnectionError(connection, v.lastError)
		}
		showOverviewText(v.body, msg)
		return
	}
	x := v.data
	lines := []string{d.text("Đã kết nối · ", "Connected · ") + endpoint}
	if v.lastError != nil || now.Sub(x.Updated) > 90*time.Second {
		lines[0] = d.text("Dữ liệu đã cũ · ", "Outdated data · ") + endpoint
		if v.lastError != nil {
			lines = append(lines, d.overviewVPSConnectionError(connection, v.lastError))
		}
	}
	notAvailable := d.text("Chưa có số liệu", "Not available")
	cpu := notAvailable
	if x.CPU != nil {
		cpu = fmt.Sprintf("%.0f%%", *x.CPU)
	}
	lines = append(lines, "CPU  ·  "+cpu)
	ram := notAvailable
	if x.MemoryTotal > 0 {
		ram = overviewSize(x.MemoryUsed) + " / " + overviewSize(x.MemoryTotal)
	}
	lines = append(lines, "RAM  ·  "+ram)
	if x.Down != nil || x.Up != nil {
		down, up := "–", "–"
		if x.Down != nil {
			down = overviewRate(*x.Down)
		}
		if x.Up != nil {
			up = overviewRate(*x.Up)
		}
		lines = append(lines, d.text("Mạng: nhận ", "Network: receive ")+down+d.text(" · gửi ", " · send ")+up)
	}
	if x.UptimeSeconds != nil {
		m := int64(*x.UptimeSeconds) / 60
		lines = append(lines, fmt.Sprintf(d.text("Thời gian chạy: %d ngày %d giờ %02d phút", "Uptime: %d d %d h %02d min"), m/1440, (m/60)%24, m%60))
	}
	if x.Disk != nil {
		lines = append(lines, "Disk  ·  "+overviewSize(x.Disk.Used)+" / "+overviewSize(x.Disk.Total))
	}
	if x.PingMS != nil {
		label := "Ping"
		if x.PingSource == "ssh" {
			label = "Ping TCP"
		}
		lines = append(lines, fmt.Sprintf("%s  ·  %.0f ms", label, *x.PingMS))
	}
	lines = append(lines, d.text("Đọc lúc ", "Read at ")+x.Updated.Format("02/01 15:04"))
	showOverviewText(v.body, strings.Join(lines, "\n"))
}

func (d *desktop) overviewVPSConnectionError(connection overview.VPSConnection, err error) string {
	switch {
	case connection.LocalPort != 0:
		return d.text("Kiểm tra đường chuyển tiếp trên PC. Dùng chế độ SSH để StatHop tự kết nối khi mở lại.", "Check the local tunnel. Use SSH mode to let StatHop reconnect on launch.")
	case errors.Is(err, overview.ErrVPSNoSSH):
		return d.text("Cài OpenSSH Client trong Tính năng tùy chọn của Windows.", "Install OpenSSH Client from Windows Optional Features.")
	case errors.Is(err, overview.ErrVPSSSHHostKey):
		return d.text("Xác minh khóa máy chủ trong Windows Terminal rồi kết nối lại.", "Verify the server host key in Windows Terminal, then reconnect.")
	case errors.Is(err, overview.ErrVPSSSHKeyPermissions):
		return d.text("OpenSSH từ chối quyền trên tệp khóa riêng. Kiểm tra quyền đọc của tệp rồi kết nối lại.", "OpenSSH rejected the private key permissions. Check who can read the key file, then reconnect.")
	case errors.Is(err, overview.ErrVPSSSHAuth):
		return d.text("SSH chưa nhận khóa đăng nhập. Kiểm tra khóa hoặc ssh-agent. Với mật khẩu, dùng cổng chuyển tiếp có sẵn.", "SSH key rejected. Check your key or ssh-agent. For password login, use an existing local tunnel.")
	case errors.Is(err, overview.ErrVPSPrometheus):
		return fmt.Sprintf(d.text("Kiểm tra Prometheus trên VPS tại %s và quyền chuyển tiếp SSH.", "Check VPS Prometheus at %s and SSH forwarding permissions."), connection.PrometheusAddress())
	case errors.Is(err, overview.ErrVPSMetrics):
		return d.text("Đã tới Prometheus. Kiểm tra có đúng một Node Exporter đang gửi số liệu mới.", "Prometheus responded. Check that exactly one Node Exporter is sending fresh data.")
	default:
		return d.text("Không kết nối được SSH. Kiểm tra địa chỉ, cổng và kết nối mạng.", "SSH connection failed. Check the host, port and network.")
	}
}
