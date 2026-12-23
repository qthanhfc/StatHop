package overview

import (
	"regexp"
	"time"
)

// PhoneDisplay holds the choices from Settings that change how a phone shows
// the Overview. The values in the snapshot keep their usual units.
type PhoneDisplay struct {
	Hour12     bool `json:"hour12,omitempty"`
	Fahrenheit bool `json:"fahrenheit,omitempty"`
	Private    bool `json:"private,omitempty"`
	// Lunar shows Vietnamese lunar dates and holidays: "on", "off", or by the
	// language and clock of the phone when empty.
	Lunar string `json:"lunar,omitempty"`
	// Timezone names a fixed clock zone. OffsetMinutes follows the PC clock.
	// Without either, the clock uses the weather place.
	Timezone      string `json:"timezone,omitempty"`
	OffsetMinutes *int   `json:"offsetMinutes,omitempty"`
}

// ClockSystem follows the time zone of Windows.
const ClockSystem = "system"

func ValidClockZone(zone string) bool {
	if zone == "" || zone == ClockSystem {
		return true
	}
	if zone == "Local" || len(zone) > 64 {
		return false
	}
	_, err := time.LoadLocation(zone)
	return err == nil
}

func ValidLunar(choice string) bool { return choice == "" || choice == "on" || choice == "off" }

func (d *PhoneDisplay) SetClock(zone string, now time.Time) {
	d.Timezone, d.OffsetMinutes = "", nil
	if zone == ClockSystem {
		_, seconds := now.Local().Zone()
		minutes := seconds / 60
		d.OffsetMinutes = &minutes
	} else {
		d.Timezone = zone
	}
}

var emailAddress = regexp.MustCompile(`[^\s@<>()]+@[^\s@<>()]+`)

func hideEmail(text string) string { return emailAddress.ReplaceAllString(text, "•••") }

// WithoutPersonalInfo removes what a bystander should not read on a phone that
// lies on the desk: the computer name, account plans, and email
// addresses. PhoneAgenda has its own version. The snapshot itself stays unchanged.
func (p PhoneDashboard) WithoutPersonalInfo() PhoneDashboard {
	p.Host.Name = ""
	p.AI.Claude.Plan, p.AI.Codex.Plan, p.AI.Antigravity.Plan = "", "", ""
	p.VPSList = append(p.VPSList[:0:0], p.VPSList...)
	for i := range p.VPSList {
		p.VPSList[i].Label = hideEmail(p.VPSList[i].Label)
	}
	if len(p.VPSList) > 0 {
		p.VPS = &p.VPSList[0]
	}
	p.ExtraAI = append(p.ExtraAI[:0:0], p.ExtraAI...)
	for i := range p.ExtraAI {
		p.ExtraAI[i].Name = hideEmail(p.ExtraAI[i].Name)
		p.ExtraAI[i].Usage.Plan = ""
	}
	return p
}
