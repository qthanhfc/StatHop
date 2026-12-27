package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"stathop/internal/overview"
	"stathop/internal/receiver"
	"stathop/internal/userdata"
)

type studioLayoutVersion struct {
	When    int64                    `json:"when"`
	Profile string                   `json:"profile"`
	Draft   overview.DashboardLayout `json:"draft"`
}

type studioLayoutFile struct {
	Drafts   map[string]overview.DashboardLayout `json:"drafts"`
	Versions []studioLayoutVersion               `json:"versions"`
}

type studioLayoutEditor struct {
	studioLayoutFile
	path  string
	err   error
	reply studioLayoutReply
	// imported tells the open editor to load the drafts again.
	imported int
}

type studioLayoutReply struct {
	Seq     int
	OK      bool
	Message string
}

type studioLayoutState struct {
	studioLayoutFile
	Targets  []receiver.DashboardTarget
	Reply    studioLayoutReply
	ReadOnly bool
	Imported int
}

type studioLayoutRequest struct {
	Seq     int
	Profile string
	Target  string
	Draft   overview.DashboardLayout
}

func studioLayoutProfile(profile string) bool {
	return profile == "work" || profile == "evening" || profile == "weekend"
}

func (file studioLayoutFile) validate() error {
	for profile, draft := range file.Drafts {
		if !studioLayoutProfile(profile) || draft.Validate() != nil {
			return errors.New("invalid layout profile")
		}
	}
	for _, version := range file.Versions {
		if !studioLayoutProfile(version.Profile) || version.Draft.Validate() != nil {
			return errors.New("invalid layout history")
		}
	}
	return nil
}

// importLayouts replaces the drafts on this PC. Phones keep the layout they
// have until one is applied to them.
func (s *studioView) importLayouts(file studioLayoutFile) error {
	if file.Drafts == nil {
		file.Drafts = make(map[string]overview.DashboardLayout)
	}
	file.Versions = file.Versions[:min(len(file.Versions), 20)]
	if err := writeOverviewJSON(s.layouts.path, file); err != nil {
		return err
	}
	s.layouts.studioLayoutFile, s.layouts.err = file, nil
	s.layouts.imported++
	return nil
}

func (s *studioView) loadLayouts() {
	store := &s.layouts
	store.Drafts = make(map[string]overview.DashboardLayout)
	dir, err := userdata.Settings()
	if err != nil {
		store.err = err
		return
	}
	store.path = filepath.Join(dir, "dashboard-layouts.json")
	data, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		store.err = err
		return
	}
	var file studioLayoutFile
	if err = json.Unmarshal(data, &file); err == nil {
		err = file.validate()
	}
	if err != nil {
		store.err = err
		return
	}
	if file.Drafts != nil {
		store.Drafts = file.Drafts
	}
	store.Versions = file.Versions
}

func (s *studioView) layoutState() *studioLayoutState {
	d := s.owner
	targets := d.remembered.DashboardTargets(d.english)
	if d.server != nil {
		targets = d.server.DashboardTargets(d.english)
	}
	return &studioLayoutState{
		studioLayoutFile: s.layouts.studioLayoutFile, Targets: targets,
		Reply: s.layouts.reply, ReadOnly: s.layouts.err != nil, Imported: s.layouts.imported,
	}
}

func (s *studioView) editLayout(action string, input *studioLayoutRequest) {
	if input == nil {
		return
	}
	d, store := s.owner, &s.layouts
	store.reply = studioLayoutReply{Seq: input.Seq}
	if store.err != nil {
		store.reply.Message = d.text("Không đọc được bố cục đã lưu trên PC.", "The saved layouts could not be read.")
		return
	}
	if !studioLayoutProfile(input.Profile) || input.Draft.Validate() != nil {
		store.reply.Message = d.text("Bố cục vượt lưới, chồng ô hoặc thiếu widget.", "Widgets must fit the grid without overlapping.")
		return
	}
	next := studioLayoutFile{
		Drafts: make(map[string]overview.DashboardLayout, len(store.Drafts)+1), Versions: store.Versions,
	}
	for profile, draft := range store.Drafts {
		next.Drafts[profile] = draft
	}
	next.Drafts[input.Profile] = input.Draft
	if action == "layout-backup" || action == "layout-apply" {
		next.Versions = append([]studioLayoutVersion{{time.Now().UnixMilli(), input.Profile, input.Draft}}, slices.Clone(next.Versions)...)
		next.Versions = next.Versions[:min(len(next.Versions), 20)]
	}
	if err := writeOverviewJSON(store.path, next); err != nil {
		store.reply.Message = d.text("Không lưu được bố cục trên PC.", "Could not save the layout on this computer.")
		return
	}
	store.studioLayoutFile = next
	if action == "layout-apply" {
		var err error
		if d.server != nil {
			err = d.server.ApplyDashboardLayout(input.Target, input.Draft)
		} else {
			err = d.remembered.ApplyDashboardLayout(input.Target, input.Draft)
		}
		if err != nil {
			store.reply.Message = d.text("Đã lưu bản nháp. Không gửi được tới điện thoại đã chọn.", "Draft saved. The selected phone could not receive the layout.")
			return
		}
	}
	store.reply.OK = true
	switch action {
	case "layout-backup":
		store.reply.Message = d.text("Đã sao lưu bố cục.", "Layout backed up.")
	case "layout-apply":
		store.reply.Message = d.text("Đã lưu cấu hình cho điện thoại. Đang chờ xác nhận.", "Layout saved for the phone. Waiting for confirmation.")
	default:
		store.reply.Message = d.text("Đã lưu bản nháp trên PC.", "Draft saved on this computer.")
	}
}
