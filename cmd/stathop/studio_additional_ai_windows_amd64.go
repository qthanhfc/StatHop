package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	"stathop/internal/overview"
	"stathop/internal/userdata"
	"stathop/internal/winuser"
)

const additionalAILimit = 12

type additionalAIConfig struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Source string `json:"source,omitempty"`
	Secret []byte `json:"protectedKey,omitempty"`
}

type additionalAIForm struct {
	Name, Kind, Source, Token string
	RemoveToken               bool
}

type additionalAIMonitor struct {
	config additionalAIConfig
	read   utilityRead[overview.AdditionalAIUsage]
}

type studioAIProvider struct {
	ID                 uint64
	Name, Kind, Source string
	Status, Problem    string
	HasToken           bool
	Updated            time.Time `json:",omitzero"`
	Usage              overview.AdditionalAIUsage
}

func additionalAIPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "overview-ai-sources.json")
	}
	return ""
}

func additionalAIKey(id uint64) string { return "ai:" + strconv.FormatUint(id, 10) }

func validAdditionalAI(config additionalAIConfig) bool {
	if config.ID == 0 || config.ID >= 1<<53 || strings.TrimSpace(config.Name) == "" || len([]rune(config.Name)) > 60 || len(config.Secret) > 4096 {
		return false
	}
	switch config.Kind {
	case overview.AISourceOpenRouter:
		return config.Source == "" && len(config.Secret) > 0
	case overview.AISourceAPI:
		u := overview.AIUsageURL(config.Source)
		return u != nil && (len(config.Secret) == 0 || u.Scheme == "https")
	case overview.AISourceFile:
		return len(config.Secret) == 0 && strings.EqualFold(filepath.Ext(config.Source), ".json") &&
			len(config.Source) <= 2048 && len(filepath.VolumeName(config.Source)) == 2 && filepath.IsAbs(config.Source)
	default:
		return false
	}
}

func loadAdditionalAI(path string) []*additionalAIMonitor {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const limit = 128 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	var rows []additionalAIConfig
	if err != nil || len(data) > limit || json.Unmarshal(data, &rows) != nil || len(rows) > additionalAILimit {
		return nil
	}
	seen := map[uint64]bool{}
	var monitors []*additionalAIMonitor
	for _, config := range rows {
		if validAdditionalAI(config) && !seen[config.ID] {
			seen[config.ID] = true
			monitors = append(monitors, &additionalAIMonitor{config: config})
		}
	}
	return monitors
}

func (d *desktop) additionalAIViews(now time.Time) []studioAIProvider {
	var views []studioAIProvider
	for _, monitor := range d.dashboard.overview.additionalAI {
		config := monitor.config
		views = append(views, studioAIProvider{ID: config.ID, Name: config.Name, Kind: config.Kind, Source: config.Source,
			Status: monitor.read.status(now), Problem: utilityProblem(d, monitor.read.err), HasToken: len(config.Secret) > 0,
			Updated: monitor.read.updated, Usage: monitor.read.data})
	}
	return views
}

func (d *desktop) refreshAdditionalAI(scope string, now time.Time, manual bool) {
	for _, monitor := range d.dashboard.overview.additionalAI {
		config := monitor.config
		key := additionalAIKey(config.ID)
		if scope != "all" && scope != key {
			continue
		}
		refreshUtility(d, key, &monitor.read, now, manual, func(ctx context.Context) (overview.AdditionalAIUsage, error) {
			var token []byte
			if len(config.Secret) > 0 {
				var err error
				token, err = winuser.Unprotect(config.Secret)
				if err != nil {
					return overview.AdditionalAIUsage{}, overview.ErrAISourceAuth
				}
				defer clear(token)
			}
			return overview.ReadAdditionalAIUsage(ctx, config.Kind, config.Source, token)
		})
	}
}

func additionalAIFromForm(old additionalAIConfig, form additionalAIForm) (additionalAIConfig, error) {
	config := additionalAIConfig{ID: old.ID, Name: strings.Join(strings.Fields(form.Name), " "), Kind: form.Kind, Source: strings.TrimSpace(form.Source)}
	if config.Kind == overview.AISourceOpenRouter {
		config.Source = ""
	}
	if config.Kind != overview.AISourceFile {
		key := strings.TrimSpace(form.Token)
		switch {
		case key != "":
			if len(key) > 512 || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
				return config, overview.ErrAISourceAuth
			}
			var err error
			config.Secret, err = winuser.Protect([]byte(key))
			if err != nil {
				return config, overview.ErrAISourceAuth
			}
		case !form.RemoveToken && old.Kind == config.Kind && old.Source == config.Source:
			config.Secret = old.Secret
		}
	}
	if !validAdditionalAI(config) {
		return config, errors.New("invalid AI source configuration")
	}
	return config, nil
}

func (s *studioView) editAdditionalAI(r studioAction) {
	d := s.owner
	o := &d.dashboard.overview
	s.aiNotice, s.previous = "", ""
	if r.Action == "ai-source-file" {
		picker := walk.FileDialog{Title: d.text("Chọn tệp số liệu AI", "Choose AI usage file"), Filter: "JSON (*.json)|*.json"}
		ok, err := picker.ShowOpen(d.window)
		if err != nil {
			s.aiNotice = d.text("Không mở được trình chọn tệp.", "Could not open the file picker.")
		} else if ok {
			s.aiFile, s.aiFileRevision = picker.FilePath, s.aiFileRevision+1
		}
		return
	}
	index := slices.IndexFunc(o.additionalAI, func(m *additionalAIMonitor) bool { return m.config.ID == r.ID })
	if r.ID != 0 && index < 0 || r.Action == "ai-source-remove" && index < 0 {
		return
	}
	var config additionalAIConfig
	if index >= 0 {
		config = o.additionalAI[index].config
	} else {
		if len(o.additionalAI) >= additionalAILimit {
			s.aiNotice = d.text("Đã đạt giới hạn 12 nguồn AI bổ sung.", "The limit is 12 additional AI sources.")
			return
		}
		config.ID = uint64(time.Now().UnixMicro())
		for _, monitor := range o.additionalAI {
			config.ID = max(config.ID, monitor.config.ID+1)
		}
	}
	next := slices.Clone(o.additionalAI)
	if r.Action == "ai-source-remove" {
		next = slices.Delete(next, index, index+1)
	} else {
		if r.AISource == nil {
			return
		}
		updated, err := additionalAIFromForm(config, *r.AISource)
		if err != nil {
			s.aiNotice = d.text("Kiểm tra tên, đường dẫn hoặc khóa API. OpenRouter cần khóa API và API tùy chỉnh có khóa phải dùng HTTPS.",
				"Check the name, path, or API key. OpenRouter needs an API key and authenticated custom APIs must use HTTPS.")
			return
		}
		monitor := &additionalAIMonitor{config: updated}
		if index < 0 {
			next = append(next, monitor)
		} else {
			next[index] = monitor
		}
	}
	rows := make([]additionalAIConfig, 0, len(next))
	for _, monitor := range next {
		rows = append(rows, monitor.config)
	}
	if err := writeOverviewJSON(additionalAIPath(), rows); err != nil {
		s.aiNotice = d.text("Không lưu được nguồn AI.", "Could not save the AI source.")
		return
	}
	key := additionalAIKey(config.ID)
	if index >= 0 {
		old := o.additionalAI[index]
		if r.Action != "ai-source-remove" && config.Kind == next[index].config.Kind && config.Source == next[index].config.Source &&
			bytes.Equal(config.Secret, next[index].config.Secret) {
			old.config = next[index].config
			next[index] = old
		} else {
			old.read.reset()
			s.sourceCheck.finish(key, "skipped", d.text("Cấu hình nguồn đã thay đổi.", "The source configuration changed."), time.Now())
		}
	}
	o.additionalAI = next
	s.aiSaved++
	d.refreshAdditionalAI(key, time.Now(), true)
	d.publishPhoneExtras(time.Now())
}
