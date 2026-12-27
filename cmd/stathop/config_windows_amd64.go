package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"stathop/internal/imagestore"
	"stathop/internal/market"
	"stathop/internal/overview"
	"stathop/internal/receiver"
	"stathop/internal/translation"
	"stathop/internal/updates"
	"stathop/internal/userdata"
)

const (
	configFormat     = "stathop-config"
	configVersion    = 1
	configLimit      = 1 << 20
	configBackups    = 5
	configFileFilter = "StatHop (*.json)|*.json"
)

// configFile is the settings file a person can move to another PC. It has no
// keys, protected links, paired phones, certificates, local file paths or apps.
// A missing section leaves the current settings of that section alone.
type configFile struct {
	Format  string    `json:"format"`
	Version int       `json:"version"`
	App     string    `json:"app"`
	Created time.Time `json:"created"`

	Preferences *configPreferences     `json:"preferences,omitempty"`
	Display     *displayOptions        `json:"display,omitempty"`
	Limits      *imagestore.Policy     `json:"limits,omitempty"`
	Remote      *configRemote          `json:"remote,omitempty"`
	Shortcuts   *[]windowsMediaApp     `json:"shortcuts,omitempty"`
	Layouts     *studioLayoutFile      `json:"layouts,omitempty"`
	Alerts      *configAlerts          `json:"alerts,omitempty"`
	Agenda      *configAgenda          `json:"agenda,omitempty"`
	Weather     *overview.WeatherPlace `json:"weather,omitempty"`
	Market      *market.Settings       `json:"market,omitempty"`
	GitHub      *configGitHub          `json:"github,omitempty"`
	VPS         *configVPS             `json:"vps,omitempty"`
	AI          *[]configAI            `json:"ai,omitempty"`
}

type configPreferences struct {
	English      bool                        `json:"english"`
	Output       *translation.LanguageOption `json:"output,omitempty"`
	SessionHours int                         `json:"sessionHours"`
}

type configRemote struct {
	Border      bool                          `json:"border"`
	IdleMinutes int                           `json:"idleMinutes"`
	Trackpad    receiver.TrackpadPreferences  `json:"trackpad"`
	MediaCover  bool                          `json:"mediaCover"`
	System      map[receiver.MediaAction]bool `json:"system,omitempty"`
}

type configAlerts struct {
	Rules []overview.AlertRule `json:"rules"`
	Quiet bool                 `json:"quiet"`
	Start int                  `json:"start"`
	End   int                  `json:"end"`
}

// configAgenda has no connected calendar and no notices for single events.
type configAgenda struct {
	Reminders  []overview.Reminder  `json:"reminders"`
	Countdowns []overview.Countdown `json:"countdowns"`
	Lead       int                  `json:"lead"`
}

func (a configAgenda) agenda() overview.Agenda {
	return overview.Agenda{Reminders: a.Reminders, Countdowns: a.Countdowns, Lead: a.Lead}
}

type configGitHub struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch,omitempty"`
}

type configVPS struct {
	Primary overviewVPSSettings     `json:"primary"`
	Extra   []additionalVPSSettings `json:"extra"`
}

type configAI struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Source   string `json:"source,omitempty"`
	NeedsKey bool   `json:"needsKey,omitempty"`
}

var errConfigFormat = errors.New("not a StatHop settings file")

func (d *desktop) exportConfig(now time.Time) configFile {
	o := &d.dashboard.overview
	config := configFile{Format: configFormat, Version: configVersion, App: updates.Version, Created: now.UTC().Truncate(time.Second)}
	preferences := configPreferences{English: d.english, SessionHours: int(d.nextLifetime / time.Hour)}
	if option := d.output.Choice(); option.Code != "" {
		preferences.Output = &option
	}
	config.Preferences = &preferences
	display := d.options.displayOptions
	config.Display = &display
	if d.images != nil {
		policy := d.images.Policy()
		config.Limits = &policy
	}
	config.Remote = &configRemote{Border: d.remote.Border, IdleMinutes: d.remote.IdleMinutes, Trackpad: d.remote.Trackpad,
		MediaCover: d.remote.MediaCover, System: d.remote.System}
	if d.mediaApps != nil {
		shortcuts := []windowsMediaApp{}
		d.mediaApps.mu.RLock()
		for _, app := range d.mediaApps.selected {
			if portableShortcut(app) {
				shortcuts = append(shortcuts, app)
			}
		}
		d.mediaApps.mu.RUnlock()
		config.Shortcuts = &shortcuts
	}
	if d.studio.layouts.err == nil && len(d.studio.layouts.Drafts) > 0 {
		config.Layouts = &d.studio.layouts.studioLayoutFile
	}
	if alerts := d.studio.alerts.file; alerts.Rules != nil {
		config.Alerts = &configAlerts{Rules: alerts.Rules, Quiet: alerts.Quiet, Start: alerts.Start, End: alerts.End}
	}
	agenda := d.agenda.snapshot()
	config.Agenda = &configAgenda{Reminders: agenda.Reminders, Countdowns: agenda.Countdowns, Lead: agenda.Lead}
	if o.weatherPlace.Valid() {
		place := o.weatherPlace
		config.Weather = &place
	}
	if o.market != nil {
		prices := o.market.Settings()
		config.Market = &prices
	}
	if repo := o.utilities.settings.Repo; repo != "" {
		config.GitHub = &configGitHub{Repo: repo, Branch: o.utilities.settings.Branch}
	}
	if o.vpsFleet.loadErr == nil {
		vps := configVPS{Primary: o.vps.settings, Extra: []additionalVPSSettings{}}
		for _, target := range o.vpsFleet.extra {
			vps.Extra = append(vps.Extra, additionalVPSSettings{target.id, target.settings})
		}
		config.VPS = &vps
	}
	ai := []configAI{}
	for _, monitor := range o.additionalAI {
		// A file source is a path on this PC.
		if c := monitor.config; c.Kind != overview.AISourceFile {
			ai = append(ai, configAI{Name: c.Name, Kind: c.Kind, Source: c.Source, NeedsKey: len(c.Secret) > 0})
		}
	}
	config.AI = &ai
	return config
}

// portableShortcut excludes programs: their paths and arguments belong to one
// PC, and a settings file must not be able to choose what runs here.
func portableShortcut(app windowsMediaApp) bool {
	return app.Kind != "" && app.Kind != "app" && app.PackageID == "" && app.WorkingDir == "" && app.Arguments == "" &&
		strings.HasPrefix(app.ParsingName, "stathop:") && len(app.ParsingName) <= 64 &&
		validateShortcut(shortcutEdit{Name: app.Name, Kind: app.Kind, Target: app.Target, Color: app.Color})
}

func parseConfig(data []byte) (configFile, error) {
	var config configFile
	if len(data) > configLimit || json.Unmarshal(data, &config) != nil || config.Format != configFormat || config.Version != configVersion {
		return configFile{}, errConfigFormat
	}
	if !config.valid() {
		return configFile{}, errConfigFormat
	}
	return config, nil
}

func (c configFile) valid() bool {
	if p := c.Preferences; p != nil && !slices.Contains(desktopSessionLengths[:], time.Duration(p.SessionHours)*time.Hour) {
		return false
	}
	if c.Display != nil && !c.Display.valid() {
		return false
	}
	if c.Limits != nil && !c.Limits.Valid() {
		return false
	}
	if r := c.Remote; r != nil {
		if !validRemoteIdle(r.IdleMinutes) || !r.Trackpad.Valid() {
			return false
		}
		for action := range r.System {
			if !slices.Contains(remoteSystemActions, action) {
				return false
			}
		}
	}
	if c.Shortcuts != nil {
		ids := make(map[string]bool)
		for _, app := range *c.Shortcuts {
			if !portableShortcut(app) || ids[app.id()] || len(ids) >= 64 {
				return false
			}
			ids[app.id()] = true
		}
	}
	if c.Layouts != nil && c.Layouts.validate() != nil {
		return false
	}
	if a := c.Alerts; a != nil && !validAlertFile(alertFile{Rules: a.Rules, Quiet: a.Quiet, Start: a.Start, End: a.End}) {
		return false
	}
	if c.Agenda != nil && !c.Agenda.agenda().Valid() {
		return false
	}
	if c.Weather != nil && !c.Weather.Valid() {
		return false
	}
	if c.Market != nil && len(c.Market.Symbols) > 100 {
		return false
	}
	if g := c.GitHub; g != nil && (overview.NormalizeGitHubRepo(g.Repo) != g.Repo || g.Repo == "" || !validUtilityBranch(g.Branch)) {
		return false
	}
	if v := c.VPS; v != nil {
		if !validVPSLabel(v.Primary.Label) || v.Primary.Connection != (overview.VPSConnection{}) && !v.Primary.Connection.Valid() ||
			v.Primary.Enabled && !v.Primary.Connection.Valid() || len(v.Extra) > 64 {
			return false
		}
		ids := map[string]bool{primaryVPSID: true}
		for _, target := range v.Extra {
			if target.ID == "" || len(target.ID) > 64 || ids[target.ID] || !validVPSLabel(target.Label) || !target.Connection.Valid() {
				return false
			}
			ids[target.ID] = true
		}
	}
	if c.AI != nil {
		if len(*c.AI) > additionalAILimit {
			return false
		}
		for _, source := range *c.AI {
			config := additionalAIConfig{ID: 1, Name: source.Name, Kind: source.Kind, Source: source.Source}
			if source.Kind == overview.AISourceOpenRouter {
				config.Secret = []byte{1}
			}
			if source.Kind == overview.AISourceFile || !validAdditionalAI(config) {
				return false
			}
		}
	}
	return true
}

type configResult struct {
	failed []string // English section names, for the log and the message
	// needKeys lists AI sources that must be added again with their key.
	needKeys []string
}

// applyConfig replaces the settings of each section in the file. Every section
// was checked by parseConfig, so only a failed save can skip one.
func (d *desktop) applyConfig(c configFile, now time.Time) configResult {
	var result configResult
	o := &d.dashboard.overview
	section := func(name string, err error) {
		if err != nil {
			result.failed = append(result.failed, name)
		}
	}
	if p := c.Preferences; p != nil {
		d.english, d.nextLifetime = p.English, time.Duration(p.SessionHours)*time.Hour
		if p.Output != nil {
			d.output.Restore(*p.Output)
		} else {
			d.output.Select(translation.Original)
		}
		section("preferences", d.writePreferences())
	}
	if c.Display != nil {
		d.options.displayOptions = *c.Display
		d.publishOptions()
		section("appearance", d.writePreferences())
	}
	if c.Limits != nil && d.images != nil {
		section("limits", d.images.SetPolicy(*c.Limits))
	}
	if r := c.Remote; r != nil {
		next := d.remote
		next.Border, next.IdleMinutes, next.MediaCover, next.System = r.Border, r.IdleMinutes, r.MediaCover, r.System
		// Phones apply a speed only when its revision grows.
		revision := next.Trackpad.SpeedRevision + 1
		next.Trackpad = r.Trackpad
		next.Trackpad.SpeedRevision = revision
		err := writeOverviewJSON(remoteSettingsPath(), next)
		if err == nil {
			d.remote = next
			d.remoteMedia.configure(next.MediaSource, next.MediaDevice, next.MediaCover)
			d.remoteMedia.setSystem(next.System)
			if d.server != nil {
				d.server.SetTrackpadIdleTimeout(time.Duration(next.IdleMinutes) * time.Minute)
				d.server.SetTrackpadPreferences(next.Trackpad)
			}
		}
		section("remote control", err)
	}
	if c.Shortcuts != nil && d.mediaApps != nil {
		d.mediaApps.mu.RLock()
		apps := slices.DeleteFunc(slices.Clone(d.mediaApps.selected), portableShortcut)
		d.mediaApps.mu.RUnlock()
		section("shortcuts", d.mediaApps.save(append(apps, *c.Shortcuts...)))
	}
	if c.Layouts != nil {
		section("layouts", d.studio.importLayouts(*c.Layouts))
	}
	if v := c.VPS; v != nil {
		err := o.vpsFleet.replace(overviewVPSFleetPath(), v.Extra)
		if err == nil {
			if err = writeOverviewVPSSettings(overviewVPSPath(), v.Primary); err == nil {
				o.vps.apply(v.Primary)
			}
		}
		section("VPS", err)
	}
	if a := c.Alerts; a != nil {
		alerts := &d.studio.alerts
		next := alertFile{Rules: a.Rules, Quiet: a.Quiet, Start: a.Start, End: a.End, History: alerts.file.History, Active: map[string]bool{}}
		err := writeAlertFile(alerts.path, next)
		if err == nil {
			alerts.file, alerts.problem = next, false
			alerts.editedID = ""
			alerts.editRevision++
			clear(alerts.progress)
			clear(alerts.resets)
		}
		section("alerts", err)
	}
	if c.Agenda != nil {
		section("reminders", d.agenda.replace(c.Agenda.agenda()))
	}
	if c.Weather != nil {
		section("weather", d.setWeatherPlace(*c.Weather))
	}
	if c.Market != nil && o.market != nil {
		section("market", o.market.Replace(c.Market.Fit()))
	}
	if g := c.GitHub; g != nil {
		next := o.utilities.settings
		next.Repo, next.Branch = g.Repo, g.Branch
		err := writeOverviewJSON(utilitySettingsPath(), next)
		if err == nil {
			o.utilities.settings = next
			o.utilities.github.reset()
		}
		section("GitHub CI", err)
	}
	if c.AI != nil {
		missing, err := d.importAdditionalAI(*c.AI, now)
		result.needKeys = missing
		section("AI sources", err)
	}
	d.publishPhoneVPS(now)
	d.publishPhoneExtras(now)
	return result
}

// importAdditionalAI keeps the key of a source that is already set up here and
// the file sources of this PC.
func (d *desktop) importAdditionalAI(sources []configAI, now time.Time) (needKeys []string, err error) {
	o := &d.dashboard.overview
	var next []*additionalAIMonitor
	var id uint64
	for _, monitor := range o.additionalAI {
		id = max(id, monitor.config.ID)
		if monitor.config.Kind == overview.AISourceFile {
			next = append(next, monitor)
		}
	}
	for _, source := range sources {
		index := slices.IndexFunc(o.additionalAI, func(m *additionalAIMonitor) bool {
			return m.config.Kind == source.Kind && m.config.Source == source.Source && m.config.Name == source.Name && !slices.Contains(next, m)
		})
		if index >= 0 {
			next = append(next, o.additionalAI[index])
			continue
		}
		if source.NeedsKey {
			needKeys = append(needKeys, source.Name)
		}
		if source.Kind == overview.AISourceOpenRouter {
			continue // It cannot be saved without its key.
		}
		id = max(id+1, uint64(now.UnixMicro()))
		next = append(next, &additionalAIMonitor{config: additionalAIConfig{ID: id, Name: source.Name, Kind: source.Kind, Source: source.Source}})
	}
	if len(next) > additionalAILimit {
		return needKeys, errors.New("too many AI sources")
	}
	rows := make([]additionalAIConfig, 0, len(next))
	for _, monitor := range next {
		rows = append(rows, monitor.config)
	}
	if err := writeOverviewJSON(additionalAIPath(), rows); err != nil {
		return nil, err
	}
	for _, monitor := range o.additionalAI {
		if !slices.Contains(next, monitor) {
			monitor.read.reset()
		}
	}
	o.additionalAI = next
	return needKeys, nil
}

func configBackupDir() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "backups")
	}
	return ""
}

// backupConfig saves the current settings before an import replaces them.
func (d *desktop) backupConfig(dir string, now time.Time) error {
	if dir == "" {
		return os.ErrNotExist
	}
	if err := writeConfig(filepath.Join(dir, "stathop-config-"+now.Format("20060102-150405")+".json"), d.exportConfig(now)); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "stathop-config-*.json"))
	slices.Sort(old)
	for _, path := range old[:max(0, len(old)-configBackups)] {
		_ = os.Remove(path)
	}
	return nil
}

func writeConfig(path string, config configFile) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".stathop-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append(data, '\n'))
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func readConfig(path string) (configFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return configFile{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, configLimit+1))
	if err != nil {
		return configFile{}, err
	}
	return parseConfig(data)
}
