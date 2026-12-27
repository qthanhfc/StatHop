package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

func (d *desktop) exportConfigFile() {
	picker := walk.FileDialog{
		Title: d.text("Xuất cấu hình StatHop", "Export StatHop settings"), Filter: configFileFilter,
		FilePath: "StatHop-cau-hinh-" + time.Now().Format("2006-01-02") + ".json",
		Flags:    win.OFN_OVERWRITEPROMPT | win.OFN_PATHMUSTEXIST,
	}
	if d.english {
		picker.FilePath = "StatHop-settings-" + time.Now().Format("2006-01-02") + ".json"
	}
	ok, err := picker.ShowSave(d.window)
	if err == nil && !ok {
		return
	}
	if err == nil {
		path := picker.FilePath
		if !strings.EqualFold(filepath.Ext(path), ".json") {
			path += ".json"
			if _, statErr := os.Stat(path); statErr == nil && walk.MsgBox(d.window, "StatHop",
				d.text("Thay tệp đã có?", "Replace the existing file?")+"\n"+filepath.Base(path), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				return
			}
		}
		err = writeConfig(path, d.exportConfig(time.Now()))
	}
	if err != nil {
		d.logger().Error("settings not exported", "error", err)
		d.setStatus("Không xuất được cấu hình. Thử lưu vào thư mục khác.", "Could not export the settings. Try another folder.")
		return
	}
	d.logger().Info("settings exported")
	d.setStatus("Đã xuất cấu hình. Tệp không chứa khóa, mật khẩu hay điện thoại đã ghép.",
		"Settings exported. The file has no keys, passwords or paired phones.")
}

func (d *desktop) importConfigFile() {
	picker := walk.FileDialog{Title: d.text("Nhập cấu hình StatHop", "Import StatHop settings"), Filter: configFileFilter}
	ok, err := picker.ShowOpen(d.window)
	if err != nil {
		d.setStatus("Không mở được trình chọn tệp.", "Could not open the file picker.")
		return
	}
	if !ok {
		return
	}
	config, err := readConfig(picker.FilePath)
	if err != nil {
		d.logger().Warn("settings not imported", "error", err)
		if errors.Is(err, errConfigFormat) {
			d.setStatus("Tệp này không phải cấu hình StatHop hợp lệ. Chưa thay đổi gì.", "This is not a valid StatHop settings file. Nothing was changed.")
		} else {
			d.setStatus("Không đọc được tệp cấu hình.", "Could not read the settings file.")
		}
		return
	}
	if !d.confirmRemoval(d.window, d.text("Nhập cấu hình?", "Import settings?"), filepath.Base(picker.FilePath),
		d.configSummary(config)+".\n\n"+d.text("Các phần này sẽ thay thế thiết lập hiện tại. StatHop lưu bản hiện tại vào thư mục backups trước khi nhập.",
			"These sections replace the current settings. StatHop first saves the current ones in the backups folder."),
		d.text("Nhập", "Import")) {
		return
	}
	now := time.Now()
	if err := d.backupConfig(configBackupDir(), now); err != nil {
		d.logger().Error("settings backup failed", "error", err)
		d.setStatus("Chưa sao lưu được thiết lập hiện tại nên chưa nhập.", "The current settings could not be backed up, so nothing was imported.")
		return
	}
	result := d.applyConfig(config, now)
	d.logger().Info("settings imported", "failed", strings.Join(result.failed, ","), "needKeys", len(result.needKeys))
	d.fillOverviewVPS()
	d.applyLanguage()
	d.refreshRemoteBorder()
	d.refreshWeather(now, true)
	d.refreshUtilitySources("github-ci", now, true)
	d.refreshAdditionalAI("all", now, true)
	d.refreshOverviewVPS()
	switch {
	case len(result.failed) > 0:
		d.setStatus("Đã nhập, trừ các phần chưa lưu được: "+strings.Join(result.failed, ", ")+".",
			"Imported, except sections that could not be saved: "+strings.Join(result.failed, ", ")+".")
	case len(result.needKeys) > 0:
		names := strings.Join(result.needKeys, ", ")
		d.setStatus("Đã nhập cấu hình. Thêm lại khóa API cho: "+names+".", "Settings imported. Add the API key again for: "+names+".")
	default:
		d.setStatus("Đã nhập cấu hình.", "Settings imported.")
	}
}

func (d *desktop) configSummary(c configFile) string {
	var parts []string
	add := func(present bool, vi, en string) {
		if present {
			parts = append(parts, d.text(vi, en))
		}
	}
	add(c.Preferences != nil, "ngôn ngữ", "language")
	add(c.Display != nil, "giờ, đơn vị và giao diện điện thoại", "clock, units and phone appearance")
	add(c.Limits != nil, "hạn mức nhận tệp", "file limits")
	add(c.Remote != nil, "điều khiển từ xa", "remote control")
	if c.Shortcuts != nil {
		add(true, fmt.Sprintf("%d lối tắt", len(*c.Shortcuts)), fmt.Sprintf("%d shortcuts", len(*c.Shortcuts)))
	}
	add(c.Layouts != nil, "bố cục", "layouts")
	if c.Alerts != nil {
		add(true, fmt.Sprintf("%d cảnh báo", len(c.Alerts.Rules)), fmt.Sprintf("%d alerts", len(c.Alerts.Rules)))
	}
	if c.Agenda != nil {
		add(true, fmt.Sprintf("%d nhắc việc", len(c.Agenda.Reminders)), fmt.Sprintf("%d reminders", len(c.Agenda.Reminders)))
	}
	add(c.Weather != nil, "khu vực thời tiết", "weather location")
	if c.Market != nil {
		add(true, fmt.Sprintf("%d mã thị trường", len(c.Market.Fit().Symbols)), fmt.Sprintf("%d market symbols", len(c.Market.Fit().Symbols)))
	}
	add(c.GitHub != nil, "GitHub CI", "GitHub CI")
	if c.VPS != nil {
		count := len(c.VPS.Extra)
		if c.VPS.Primary.Connection.Valid() {
			count++
		}
		add(true, fmt.Sprintf("%d VPS", count), fmt.Sprintf("%d VPS", count))
	}
	if c.AI != nil {
		add(true, fmt.Sprintf("%d nguồn AI", len(*c.AI)), fmt.Sprintf("%d AI sources", len(*c.AI)))
	}
	return strings.Join(parts, " · ")
}
