package overview

import "time"

// PhoneCalendar holds the next events for the phone. The calendar's address
// stays on the PC.
type PhoneCalendar struct {
	Updated time.Time            `json:"updated,omitzero"`
	Stale   bool                 `json:"stale,omitempty"`
	Events  []PhoneCalendarEvent `json:"events"`
}

type PhoneCalendarEvent struct {
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	// Day is set for an all-day event, which has no time zone.
	Day string `json:"day,omitempty"`
}

type PhoneCI struct {
	Repo    string       `json:"repo"`
	Updated time.Time    `json:"updated,omitzero"`
	Stale   bool         `json:"stale,omitempty"`
	Runs    []PhoneCIRun `json:"runs"`
}

type PhoneCIRun struct {
	Name    string    `json:"name"`
	Branch  string    `json:"branch,omitempty"`
	State   string    `json:"state"`
	Created time.Time `json:"created"`
}

// PhoneExtraAI is one AI source added on the PC. It never carries the address,
// file path or key of the source.
type PhoneExtraAI struct {
	Name    string            `json:"name"`
	Updated time.Time         `json:"updated,omitzero"`
	Stale   bool              `json:"stale,omitempty"`
	Usage   AdditionalAIUsage `json:"usage"`
}

func NewPhoneCalendar(preview CalendarPreview, updated time.Time, stale bool, now time.Time) *PhoneCalendar {
	calendar := &PhoneCalendar{Updated: updated, Stale: stale, Events: []PhoneCalendarEvent{}}
	today := now.Format(time.DateOnly)
	for _, event := range preview.Events {
		// The source is read every few minutes, so drop what ended since then.
		// An event without a known end stays for an hour after it starts.
		if event.Day != "" && event.Day < today || event.Day == "" && now.Sub(event.Start) > time.Hour {
			continue
		}
		calendar.Events = append(calendar.Events, PhoneCalendarEvent(event))
	}
	return calendar
}

func NewPhoneCI(repo string, runs []GitHubRun, updated time.Time, stale bool) *PhoneCI {
	ci := &PhoneCI{Repo: repo, Updated: updated, Stale: stale, Runs: make([]PhoneCIRun, 0, len(runs))}
	for _, run := range runs {
		ci.Runs = append(ci.Runs, PhoneCIRun{Name: run.Name, Branch: run.Branch, State: run.State(), Created: run.Created})
	}
	return ci
}

// State reduces GitHub's status and conclusion to what the phone displays.
func (run GitHubRun) State() string {
	if run.Status != "completed" {
		if run.Status == "in_progress" {
			return "running"
		}
		return "queued"
	}
	switch run.Conclusion {
	case "success":
		return "success"
	case "failure", "timed_out", "startup_failure", "action_required":
		return "failure"
	default:
		return "neutral"
	}
}
