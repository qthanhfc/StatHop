package main

import (
	"slices"
	"time"

	"syncvoice/internal/overview"
	ui "syncvoice/internal/receiver/web"
	"syncvoice/internal/winuser"
)

// desktopOptions are the choices on the Settings page. The zero value, with the
// default appearance, is what a new installation uses.
type desktopOptions struct {
	displayOptions
	// These choices protect this PC, so a settings file from elsewhere cannot
	// change them.
	HidePersonal bool   `json:"hidePersonal,omitempty"`
	ConfirmPair  bool   `json:"confirmPair,omitempty"`
	LockMinutes  int    `json:"lockMinutes,omitempty"`
	BackupOff    bool   `json:"backupOff,omitempty"`
	BackupDir    string `json:"backupDir,omitempty"`
}

// displayOptions also travel in an exported settings file.
type displayOptions struct {
	TimeZone   string        `json:"timeZone,omitempty"`
	Hour12     bool          `json:"hour12,omitempty"`
	Fahrenheit bool          `json:"fahrenheit,omitempty"`
	Lunar      string        `json:"lunar,omitempty"`
	CloseQuits bool          `json:"closeQuits,omitempty"`
	Beta       bool          `json:"beta,omitempty"`
	Appearance ui.Appearance `json:"appearance"`
}

var lockChoices = []int{0, 5, 15, 30, 60}

func defaultOptions() desktopOptions {
	return desktopOptions{displayOptions: displayOptions{Appearance: ui.DefaultAppearance()}}
}

func (o displayOptions) valid() bool {
	return overview.ValidClockZone(o.TimeZone) && overview.ValidLunar(o.Lunar) && o.Appearance.Valid()
}

// repaired drops single values that a damaged or newer file can hold.
func (o desktopOptions) repaired() desktopOptions {
	if !overview.ValidClockZone(o.TimeZone) {
		o.TimeZone = ""
	}
	if !overview.ValidLunar(o.Lunar) {
		o.Lunar = ""
	}
	if !o.Appearance.Valid() {
		o.Appearance = ui.DefaultAppearance()
	}
	if !slices.Contains(lockChoices, o.LockMinutes) {
		o.LockMinutes = 0
	}
	return o
}

// phoneOptions is read by the receiver's own goroutines.
type phoneOptions struct {
	timeZone    string
	display     overview.PhoneDisplay
	appearance  ui.Appearance
	confirmPair bool
}

func (d *desktop) publishOptions() {
	o := &d.options
	d.phoneOptions.Store(&phoneOptions{timeZone: o.TimeZone, appearance: o.Appearance, confirmPair: o.ConfirmPair,
		display: overview.PhoneDisplay{Hour12: o.Hour12, Fahrenheit: o.Fahrenheit, Private: o.HidePersonal, Lunar: o.Lunar}})
}

func (d *desktop) currentPhoneOptions() phoneOptions {
	if o := d.phoneOptions.Load(); o != nil {
		return *o
	}
	return phoneOptions{appearance: ui.DefaultAppearance()}
}

func (d *desktop) phoneAppearance() ui.Appearance { return d.currentPhoneOptions().appearance }

func (d *desktop) confirmsPairing() bool { return d.currentPhoneOptions().confirmPair }

// phoneView is the snapshot as the phone may see it.
func (d *desktop) phoneView(snapshot overview.PhoneDashboard, now time.Time) overview.PhoneDashboard {
	options := d.currentPhoneOptions()
	snapshot.Display = options.display
	snapshot.Display.SetClock(options.timeZone, now)
	if options.display.Private {
		snapshot = snapshot.WithoutPersonalInfo()
	}
	return snapshot
}

// setOption changes one choice on the Settings page. The lock needs a check
// first, so it has its own action.
func (d *desktop) setOption(key, value string) bool {
	next := d.options
	on := value == "on"
	if key == "lunar" {
		if value == "auto" {
			value = ""
		}
		if !overview.ValidLunar(value) {
			return false
		}
		next.Lunar = value
	} else if value != "on" && value != "off" {
		switch key {
		case "timeZone":
			if !overview.ValidClockZone(value) {
				return false
			}
			next.TimeZone = value
		default:
			if !next.Appearance.Set(key, value) {
				return false
			}
		}
	} else {
		switch key {
		case "hour12":
			next.Hour12 = on
		case "fahrenheit":
			next.Fahrenheit = on
		case "tray":
			next.CloseQuits = !on
		case "hidePersonal":
			next.HidePersonal = on
		case "confirmPair":
			next.ConfirmPair = on
		case "beta":
			next.Beta = on
		case "backup":
			next.BackupOff = !on
		default:
			return false
		}
	}
	if next == d.options {
		return true
	}
	beta := next.Beta != d.options.Beta
	d.options = next
	d.publishOptions()
	d.savePreferences()
	if beta {
		d.checkUpdatesNow()
	}
	if key == "backup" && on {
		d.autoBackup.next = time.Time{}
	}
	return true
}

// clockTime is for the native dialogs. The pages format their own times.
func (d *desktop) clockTime(when time.Time) string {
	if d.options.Hour12 {
		return when.Local().Format("3:04 PM")
	}
	return when.Local().Format("15:04")
}

type studioSettings struct {
	Secrets      int
	SecretsReady bool
	BackupDir    string
	BackupLast   int64 `json:",omitempty"`
	BackupFailed bool
}

func (d *desktop) settingsState() *studioSettings {
	state := &studioSettings{SecretsReady: secretsReady(), BackupDir: d.backupDir(), BackupFailed: d.autoBackup.failed}
	if !d.autoBackup.last.IsZero() {
		state.BackupLast = d.autoBackup.last.UnixMilli()
	}
	o := &d.dashboard.overview
	for _, monitor := range o.additionalAI {
		if len(monitor.config.Secret) > 0 {
			state.Secrets++
		}
	}
	if len(o.utilities.settings.CalendarLink) > 0 {
		state.Secrets++
	}
	return state
}

var secretsProbe struct {
	until time.Time
	ready bool
}

// secretsReady checks that Windows can protect and return a value for this account.
func secretsReady() bool {
	if now := time.Now(); now.After(secretsProbe.until) {
		sealed, err := winuser.Protect([]byte("StatHop"))
		plain, openErr := winuser.Unprotect(sealed)
		secretsProbe.until = now.Add(time.Minute)
		secretsProbe.ready = err == nil && openErr == nil && string(plain) == "StatHop"
	}
	return secretsProbe.ready
}
