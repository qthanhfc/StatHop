package main

import (
	"slices"
	"time"
)

type studioSourcePC struct {
	Settings        overviewHostSettings
	Disks, Adapters []studioOption
}

func (d *desktop) sourcePCState() *studioSourcePC {
	host := &d.dashboard.overview.host
	pc := &studioSourcePC{Settings: host.settings}
	for _, disk := range host.current.Storage {
		pc.Disks = append(pc.Disks, studioOption{Code: disk.Name, Label: disk.Name})
	}
	if pc.Settings.Disk != "all" && !slices.ContainsFunc(pc.Disks, func(option studioOption) bool {
		return option.Code == pc.Settings.Disk
	}) {
		pc.Disks = append(pc.Disks, studioOption{Code: pc.Settings.Disk, Label: pc.Settings.Disk + " · " + d.text("Không khả dụng", "Unavailable"), Disabled: true})
	}
	pc.Disks = append(pc.Disks, studioOption{Code: "all", Label: d.text("Tất cả", "All drives")})
	pc.Adapters = append(pc.Adapters, studioOption{Code: "auto", Label: d.text("Tự động", "Automatic")})
	selected := pc.Settings.Adapter == "auto"
	for _, adapter := range host.current.Network.Adapters {
		label := adapter.Name
		if !adapter.Active {
			label += " · " + d.text("Ngoại tuyến", "Offline")
		}
		pc.Adapters = append(pc.Adapters, studioOption{Code: adapter.ID, Label: label})
		selected = selected || adapter.ID == pc.Settings.Adapter
	}
	if !selected {
		pc.Adapters = append(pc.Adapters, studioOption{Code: pc.Settings.Adapter, Label: d.text("Card đã lưu · Không khả dụng", "Saved adapter · Unavailable"), Disabled: true})
	}
	return pc
}

func (s *studioView) saveSourcePC(key, value string) {
	d := s.owner
	o := &d.dashboard.overview
	settings := o.host.settings
	s.previous = ""
	if !settings.edit(o.host.current, key, value) {
		s.feedback = d.text("Tùy chọn máy tính này hiện không khả dụng.", "This computer option is currently unavailable.")
		return
	}
	if settings == o.host.settings {
		return
	}
	if err := writeOverviewJSON(overviewHostPath(), settings); err != nil {
		s.feedback = d.text("Không lưu được cấu hình máy tính.", "Could not save the computer settings.")
		return
	}
	if settings.SampleSeconds != o.host.settings.SampleSeconds {
		o.host.sampleSeconds.Store(int32(settings.SampleSeconds))
		o.host.sampleRequested.Store(true)
	}
	o.host.settings = settings
	s.feedback = ""
	d.publishPhoneDashboard(time.Now(), o.supplementalAI)
}
