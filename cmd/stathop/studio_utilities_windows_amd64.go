package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	"stathop/internal/overview"
	"stathop/internal/userdata"
	"stathop/internal/winuser"
)

const utilityPeriod = 3 * time.Minute

type utilitySettings struct {
	CalendarFile string `json:"calendarFile,omitempty"`
	CalendarLink []byte `json:"calendarLink,omitempty"`
	Repo         string `json:"repo,omitempty"`
	Branch       string `json:"branch,omitempty"`
}

type utilityRead[T any] struct {
	data             T
	started, updated time.Time
	err              error
	cancel           context.CancelFunc
	revision         uint64
}

type studioUtilities struct {
	settings utilitySettings
	calendar utilityRead[overview.CalendarPreview]
	github   utilityRead[[]overview.GitHubRun]
}

type studioUtilityView struct {
	Name, Kind, Label, Branch string
	Problem, Status           string
	Updated                   time.Time `json:",omitzero"`
	Calendar                  overview.CalendarPreview
	Runs                      []overview.GitHubRun
}

func utilitySettingsPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "overview-utilities.json")
	}
	return ""
}

func readUtilitySettings(path string) utilitySettings {
	var settings utilitySettings
	if data, err := os.ReadFile(path); err != nil || len(data) > 32768 || json.Unmarshal(data, &settings) != nil {
		return utilitySettings{}
	}
	settings.Repo = overview.NormalizeGitHubRepo(settings.Repo)
	if !validUtilityBranch(settings.Branch) {
		settings.Branch = ""
	}
	return settings
}

func validUtilityBranch(branch string) bool {
	return len(branch) <= 255 && !strings.ContainsAny(branch, "\x00\r\n\t ")
}

func (u *studioUtilities) calendarKind() string {
	if u.settings.CalendarFile != "" {
		return "file"
	}
	if len(u.settings.CalendarLink) > 0 {
		return "link"
	}
	return ""
}

func (r *utilityRead[T]) reset() {
	if r.cancel != nil {
		r.cancel()
	}
	*r = utilityRead[T]{revision: r.revision + 1}
}

func (r *utilityRead[T]) status(now time.Time) string {
	if r.cancel != nil {
		return "checking"
	}
	return sourceStatus(!r.updated.IsZero(), r.updated, now, 2*utilityPeriod, sourceRead{OK: r.err == nil, At: r.started}, !r.started.IsZero())
}

// stale reports that the last read failed or that no read has worked for a while.
func (r *utilityRead[T]) stale(now time.Time) bool {
	return r.err != nil || !r.updated.IsZero() && now.Sub(r.updated) > 2*utilityPeriod+time.Minute
}

func utilityProblem(d *desktop, err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, overview.ErrCalendarFile):
		return d.text("Không mở được tệp .ics đã chọn.", "The selected .ics file could not be opened.")
	case errors.Is(err, overview.ErrCalendarFormat):
		return d.text("Nguồn không trả về lịch iCalendar hợp lệ.", "The source did not return a valid iCalendar.")
	case errors.Is(err, overview.ErrGitHubAccess):
		return d.text("Kiểm tra tên repo và quyền đọc Actions. Repo riêng tư dùng phiên đăng nhập GitHub CLI trên PC.", "Check the repository name and Actions read access. Private repositories use the PC's GitHub CLI login.")
	case errors.Is(err, overview.ErrGitHubLimit):
		return d.text("GitHub đang giới hạn số yêu cầu. Thử lại sau.", "GitHub is rate limiting requests. Try again later.")
	case errors.Is(err, overview.ErrAISourceFormat):
		return d.text("Nguồn chưa trả về số liệu AI đúng định dạng.", "The source did not return supported AI usage metrics.")
	case errors.Is(err, overview.ErrAISourceAuth):
		return d.text("Không có quyền đọc số liệu. Kiểm tra khóa API.", "Usage access was denied. Check the API key.")
	case errors.Is(err, overview.ErrAISourceLimit):
		return d.text("Nguồn đang giới hạn số yêu cầu. Thử lại sau.", "The source is rate limiting requests. Try again later.")
	case errors.Is(err, overview.ErrAISourceFile):
		return d.text("Không mở được tệp số liệu AI.", "Could not open the AI usage file.")
	default:
		return d.text("Không đọc được nguồn. Kiểm tra kết nối hoặc cấu hình đã lưu.", "The source could not be read. Check your connection or saved settings.")
	}
}

func (d *desktop) utilityViews(now time.Time) (studioUtilityView, studioUtilityView) {
	u := &d.dashboard.overview.utilities
	calendar := studioUtilityView{Name: d.text("Lịch", "Calendar"), Kind: u.calendarKind(), Calendar: u.calendar.data,
		Updated: u.calendar.updated, Status: u.calendar.status(now), Problem: utilityProblem(d, u.calendar.err)}
	if calendar.Kind == "file" {
		calendar.Label = filepath.Base(u.settings.CalendarFile)
	} else if calendar.Kind == "link" {
		calendar.Label = d.text("Liên kết iCalendar", "iCalendar link")
	}
	github := studioUtilityView{Name: "GitHub CI", Label: u.settings.Repo, Branch: u.settings.Branch, Runs: u.github.data,
		Updated: u.github.updated, Status: u.github.status(now), Problem: utilityProblem(d, u.github.err)}
	return calendar, github
}

func refreshUtility[T any](d *desktop, key string, read *utilityRead[T], now time.Time, manual bool, fetch func(context.Context) (T, error)) {
	o := &d.dashboard.overview
	if o.ctx == nil || o.ctx.Err() != nil || read.cancel != nil || !manual && now.Sub(read.started) < utilityPeriod {
		return
	}
	ctx, cancel := context.WithTimeout(o.ctx, 15*time.Second)
	read.started, read.cancel = now, cancel
	revision := read.revision
	go func() {
		defer cancel()
		result, err := fetch(ctx)
		d.onUI(func() {
			if read.revision != revision {
				return
			}
			read.cancel, read.err = nil, err
			finished := time.Now()
			if err == nil {
				read.data, read.updated = result, finished
			}
			d.studio.sourceCheck.finish(key, read.status(finished), utilityProblem(d, err), finished)
			d.logSource(key, err == nil, err)
			d.publishPhoneExtras(finished)
			d.studio.refresh()
		})
	}()
}

func (d *desktop) refreshUtilitySources(scope string, now time.Time, manual bool) {
	u := &d.dashboard.overview.utilities
	if kind := u.calendarKind(); kind != "" && (scope == "all" || scope == "calendar") {
		settings := u.settings
		refreshUtility(d, "calendar", &u.calendar, now, manual, func(ctx context.Context) (overview.CalendarPreview, error) {
			source := settings.CalendarFile
			if kind == "link" {
				plain, err := winuser.Unprotect(settings.CalendarLink)
				if err != nil {
					return overview.CalendarPreview{}, overview.ErrSourceRead
				}
				source = string(plain)
				clear(plain)
			}
			return overview.ReadCalendar(ctx, kind, source, now)
		})
	}
	if repo := u.settings.Repo; repo != "" && (scope == "all" || scope == "github-ci") {
		branch := u.settings.Branch
		refreshUtility(d, "github-ci", &u.github, now, manual, func(ctx context.Context) ([]overview.GitHubRun, error) {
			return overview.ReadGitHubCI(ctx, repo, branch)
		})
	}
}

func (s *studioView) editUtility(r studioAction) {
	d := s.owner
	u := &d.dashboard.overview.utilities
	settings := u.settings
	key := "calendar"
	s.utilityNotice = ""
	s.previous = ""
	switch r.Action {
	case "calendar-file":
		picker := walk.FileDialog{Title: d.text("Chọn tệp iCalendar", "Choose iCalendar file"), Filter: "iCalendar (*.ics)|*.ics"}
		ok, err := picker.ShowOpen(d.window)
		if err != nil {
			s.utilityNotice = d.text("Không mở được trình chọn tệp.", "Could not open the file picker.")
			return
		}
		if !ok {
			return
		}
		settings.CalendarFile, settings.CalendarLink = picker.FilePath, nil
	case "calendar-link":
		u := overview.CalendarURL(r.Value)
		if u == nil {
			s.utilityNotice = d.text("Nhập liên kết HTTPS hoặc webcal hợp lệ.", "Enter a valid HTTPS or webcal link.")
			return
		}
		link, err := winuser.Protect([]byte(u.String()))
		if err != nil {
			s.utilityNotice = d.text("Windows không lưu được liên kết lịch.", "Windows could not protect the calendar link.")
			return
		}
		settings.CalendarFile, settings.CalendarLink = "", link
	case "github-ci-save":
		key = "github-ci"
		settings.Repo, settings.Branch = overview.NormalizeGitHubRepo(r.Value), strings.TrimSpace(r.Key)
		if settings.Repo == "" || !validUtilityBranch(settings.Branch) {
			s.utilityNotice = d.text("Nhập repo dạng owner/repo và tên nhánh hợp lệ.", "Enter an owner/repo and a valid branch name.")
			return
		}
	case "calendar-remove":
		settings.CalendarFile, settings.CalendarLink = "", nil
	case "github-ci-remove":
		key = "github-ci"
		settings.Repo, settings.Branch = "", ""
	}
	if r.Action == "github-ci-save" && settings.Repo == u.settings.Repo && settings.Branch == u.settings.Branch ||
		r.Action == "calendar-file" && settings.CalendarFile == u.settings.CalendarFile {
		d.refreshUtilitySources(key, time.Now(), true)
		s.utilitySaved++
		return
	}
	if err := writeOverviewJSON(utilitySettingsPath(), settings); err != nil {
		s.utilityNotice = d.text("Không lưu được cấu hình nguồn.", "Could not save source settings.")
		return
	}
	u.settings = settings
	if key == "calendar" {
		u.calendar.reset()
	} else {
		u.github.reset()
	}
	if r.Action == "calendar-remove" || r.Action == "github-ci-remove" {
		s.sourceCheck.finish(key, "skipped", d.text("Đã ngắt nguồn.", "Source disconnected."), time.Now())
	} else {
		d.refreshUtilitySources(key, time.Now(), true)
	}
	d.publishPhoneExtras(time.Now())
	s.utilitySaved++
}

func (s *studioView) openGitHubRun(idText string) {
	d := s.owner
	u := &d.dashboard.overview.utilities
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || u.settings.Repo == "" {
		return
	}
	for _, run := range u.github.data {
		if run.ID == id {
			d.openOverviewLink("https://github.com/" + u.settings.Repo + "/actions/runs/" + strconv.FormatInt(id, 10))
			return
		}
	}
}
