package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"stathop/internal/overview"
	"stathop/internal/userdata"
)

type overviewHostSettings struct {
	Disk          string `json:"disk"`
	Adapter       string `json:"adapter"`
	SampleSeconds int    `json:"sampleSeconds"`
}

func overviewHostPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "overview-host.json")
	}
	return ""
}

func hostSampleSeconds(seconds int) bool {
	return seconds == 2 || seconds == 5 || seconds == 10
}

func readOverviewHostSettings(path string) overviewHostSettings {
	settings := overviewHostSettings{Disk: "C:", Adapter: "auto", SampleSeconds: 2}
	f, err := os.Open(path)
	if err != nil {
		return settings
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 2049))
	var saved overviewHostSettings
	if err != nil || len(b) > 2048 || json.Unmarshal(b, &saved) != nil {
		return settings
	}
	disk := strings.ToUpper(saved.Disk)
	if saved.Disk == "all" {
		settings.Disk = saved.Disk
	} else if len(disk) == 2 && disk[0] >= 'A' && disk[0] <= 'Z' && disk[1] == ':' {
		settings.Disk = disk
	}
	if len(saved.Adapter) == 38 {
		if guid, err := windows.GUIDFromString(saved.Adapter); err == nil && guid != (windows.GUID{}) {
			settings.Adapter = guid.String()
		}
	}
	if hostSampleSeconds(saved.SampleSeconds) {
		settings.SampleSeconds = saved.SampleSeconds
	}
	return settings
}

func (settings *overviewHostSettings) edit(current overview.HostSnapshot, key, value string) bool {
	switch key {
	case "disk":
		if value != "all" && !slices.ContainsFunc(current.Storage, func(disk overview.HostDisk) bool { return disk.Name == value }) {
			return false
		}
		settings.Disk = value
	case "adapter":
		if value != "auto" && !slices.ContainsFunc(current.Network.Adapters, func(adapter overview.HostAdapter) bool { return adapter.ID == value }) {
			return false
		}
		settings.Adapter = value
	case "sampleSeconds":
		seconds, err := strconv.Atoi(value)
		if err != nil || !hostSampleSeconds(seconds) {
			return false
		}
		settings.SampleSeconds = seconds
	default:
		return false
	}
	return true
}

func (d *desktop) currentPhoneHost() overview.PhoneHost {
	o := &d.dashboard.overview
	settings := o.host.settings
	return o.host.current.PhoneHost(d.name, o.phoneOS, o.sensors, settings.Disk, settings.Adapter)
}
