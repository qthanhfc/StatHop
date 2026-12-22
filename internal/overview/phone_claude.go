package overview

import (
	"bufio"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type claudeCLIAccount struct {
	LoggedIn         bool   `json:"loggedIn"`
	AuthMethod       string `json:"authMethod"`
	Organization     string `json:"orgId"`
	SubscriptionType string `json:"subscriptionType"`
	PlanTier         string `json:"planTier"`
}

func (a claudeCLIAccount) matches(desktopOrg string) bool {
	return a.LoggedIn && a.AuthMethod == "claude.ai" && (desktopOrg == "" || a.Organization == desktopOrg)
}

func (a claudeCLIAccount) plan() string {
	switch strings.ToLower(a.SubscriptionType) {
	case "free":
		return "Free"
	case "pro":
		return "Pro"
	case "max":
		switch strings.ToLower(a.PlanTier) {
		case "max_5x", "max5x", "max-5x":
			return "Max 5×"
		case "max_20x", "max20x", "max-20x":
			return "Max 20×"
		default:
			return "Max"
		}
	case "ultra":
		return "Ultra"
	case "team":
		return "Team"
	case "enterprise":
		return "Enterprise"
	default:
		return ""
	}
}

var claudeCLILimitPattern = regexp.MustCompile(`(?i)^(Current session|Current week(?: \(all models\))?):\s*(\d+(?:\.\d+)?)% used\b(.*)$`)
var claudeCLIResetPattern = regexp.MustCompile(`(?i)\bresets?\s+([A-Z]{3} \d{1,2}, \d{1,2}(?::\d{2})?\s*[ap]m) \(UTC\)`)

func parseClaudeCLIUsage(raw []byte, now time.Time) PhoneUsage {
	var reply struct {
		Command string `json:"local_command"`
		IsError bool   `json:"is_error"`
		Turns   *int   `json:"num_turns"`
		Result  string `json:"result"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.IsError || reply.Command != "usage" || reply.Turns == nil || *reply.Turns != 0 {
		return PhoneUsage{}
	}
	var out PhoneUsage
	for _, line := range strings.Split(reply.Result, "\n") {
		match := claudeCLILimitPattern.FindStringSubmatch(strings.Join(strings.Fields(line), " "))
		if match == nil {
			continue
		}
		used, err := strconv.ParseFloat(match[2], 64)
		if err != nil || used < 0 || used > 100 {
			continue
		}
		window, limit := 5*time.Hour, &out.FiveHours
		if strings.HasPrefix(strings.ToLower(match[1]), "current week") {
			window, limit = 7*24*time.Hour, &out.Week
		}
		*limit = &PhoneLimit{Used: &used, Reset: parseClaudeCLIReset(match[3], now, window)}
	}
	if out.FiveHours != nil || out.Week != nil {
		out.Updated = now
	}
	return out
}

func parseClaudeCLIReset(text string, now time.Time, window time.Duration) int64 {
	match := claudeCLIResetPattern.FindStringSubmatch(text)
	if match == nil {
		return 0
	}
	now = now.UTC()
	stamp := strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(match[1]), " am", "am"), " pm", "pm")
	for _, year := range []int{now.Year(), now.Year() + 1, now.Year() - 1} {
		for _, layout := range []string{"2006 Jan 2, 3:04pm", "2006 Jan 2, 3pm"} {
			reset, err := time.Parse(layout, strconv.Itoa(year)+" "+stamp)
			if err == nil && !reset.Before(now.Truncate(time.Minute)) && !reset.After(now.Add(window+time.Minute)) {
				return reset.Unix()
			}
		}
	}
	return 0
}

// Claude Desktop keeps a rolling series of percentage samples for its Usage display.
// The file does not provide reset times, plan names, or token totals.
func readClaudeDesktopQuota(path, organization string, now time.Time) PhoneUsage {
	var history struct {
		Version int `json:"version"`
		Samples []struct {
			Millis       int64  `json:"t"`
			Organization string `json:"org"`
			Usage        struct {
				FiveHours *float64 `json:"fh"`
				Week      *float64 `json:"sd"`
			} `json:"u"`
		} `json:"samples"`
	}
	if !readPhoneJSON(path, 1<<20, &history) || history.Version != 2 {
		return PhoneUsage{}
	}
	var quota PhoneUsage
	for _, sample := range history.Samples {
		if organization != "" && sample.Organization != organization {
			continue
		}
		at := time.UnixMilli(sample.Millis)
		age := now.Sub(at)
		if age < -time.Minute || age > 25*time.Minute || !at.After(quota.Updated) {
			continue
		}
		quota = PhoneUsage{Updated: at}
		if value := sample.Usage.FiveHours; value != nil && *value >= 0 && *value <= 100 {
			quota.FiveHours = &PhoneLimit{Used: value}
		}
		if value := sample.Usage.Week; value != nil && *value >= 0 && *value <= 100 {
			quota.Week = &PhoneLimit{Used: value}
		}
	}
	if quota.FiveHours == nil && quota.Week == nil {
		return PhoneUsage{}
	}
	return quota
}

type claudeTokenCounts struct {
	Input  int64 `json:"input_tokens"`
	Output int64 `json:"output_tokens"`
	Write  int64 `json:"cache_creation_input_tokens"`
	Read   int64 `json:"cache_read_input_tokens"`
}

func (c claudeTokenCounts) total() int64 {
	return c.Input + c.Output + c.Write + c.Read
}

type claudeTokenEvent struct {
	At     time.Time
	Counts claudeTokenCounts
}

// Read only usage fields from local Claude Code and Desktop agent sessions.
// Multiple assistant records can describe the same streamed model message.
func readClaudeSessionUsage(ctx context.Context, roots []string, now time.Time) PhoneUsage {
	today, monday := HanoiUsageDates(now)
	start, _ := time.ParseInLocation(time.DateOnly, monday, hanoiTime)
	events := make(map[string]claudeTokenEvent)
	var hasLogs, incomplete bool
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if !os.IsNotExist(err) {
					incomplete = true
				}
				return nil
			}
			if filepath.Ext(path) != ".jsonl" || !entry.Type().IsRegular() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				incomplete = true
				return nil
			}
			hasLogs = true
			if !info.ModTime().Before(start) && !readClaudeTokenEvents(ctx, path, start, now, events) {
				incomplete = true
			}
			return nil
		})
	}
	if ctx.Err() != nil || !hasLogs || incomplete {
		return PhoneUsage{}
	}
	var dayTotal, weekTotal, requests int64
	for _, event := range events {
		weekTotal += event.Counts.total()
		if event.At.In(hanoiTime).Format(time.DateOnly) == today {
			dayTotal += event.Counts.total()
			requests++
		}
	}
	return PhoneUsage{Updated: now, Today: &dayTotal, WeekTokens: &weekTotal, Requests: &requests}
}

func readClaudeTokenEvents(ctx context.Context, path string, start, now time.Time, events map[string]claudeTokenEvent) bool {
	f, err := os.Open(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	for scanner.Scan() && ctx.Err() == nil {
		var entry struct {
			Type      string    `json:"type"`
			Timestamp time.Time `json:"timestamp"`
			AuditedAt time.Time `json:"_audit_timestamp"`
			Message   struct {
				ID    string             `json:"id"`
				Usage *claudeTokenCounts `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &entry) != nil || entry.Type != "assistant" || entry.Message.ID == "" || entry.Message.Usage == nil {
			continue
		}
		at := entry.Timestamp
		if at.IsZero() {
			at = entry.AuditedAt
		}
		if at.Before(start) || at.After(now.Add(time.Minute)) {
			continue
		}
		counts := *entry.Message.Usage
		if counts.Input < 0 || counts.Input > 1e9 || counts.Output < 0 || counts.Output > 1e9 ||
			counts.Write < 0 || counts.Write > 1e9 || counts.Read < 0 || counts.Read > 1e9 || counts.total() == 0 {
			continue
		}
		id := entry.Message.ID
		if old, exists := events[id]; exists {
			counts.Input = max(counts.Input, old.Counts.Input)
			counts.Output = max(counts.Output, old.Counts.Output)
			counts.Write = max(counts.Write, old.Counts.Write)
			counts.Read = max(counts.Read, old.Counts.Read)
			if old.At.Before(at) {
				at = old.At
			}
		}
		events[id] = claudeTokenEvent{At: at, Counts: counts}
	}
	return scanner.Err() == nil
}
