package overview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"
)

func readAntigravityQuota(ctx context.Context, path string, now time.Time) PhoneUsage {
	cmd := exec.CommandContext(ctx, path, "usage", "--json")
	configureCommand(cmd)
	var output quotaCommandOutput
	cmd.Stdout = &output
	cmd.WaitDelay = time.Second
	if cmd.Run() != nil {
		return PhoneUsage{}
	}
	return parseAntigravityQuota(output.data.Bytes(), now)
}

type quotaCommandOutput struct{ data bytes.Buffer }

func (b *quotaCommandOutput) Write(p []byte) (int, error) {
	if len(p) > (256<<10)-b.data.Len() {
		return 0, errors.New("Antigravity quota response too large")
	}
	return b.data.Write(p)
}

func parseAntigravityQuota(body []byte, now time.Time) PhoneUsage {
	var response struct {
		Status  string `json:"status"`
		Command struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Name    string `json:"name"`
					Buckets []struct {
						Window    string     `json:"window"`
						Remaining *float64   `json:"remaining_fraction"`
						Reset     *time.Time `json:"reset_time"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(body, &response) != nil || response.Status != "SUCCESS" || response.Command.Name != "usage" {
		return PhoneUsage{}
	}
	var first PhoneUsage
	for _, group := range response.Command.Data.Groups {
		if group.Name == "" || len(group.Name) > 80 {
			continue
		}
		quota := PhoneUsage{Updated: now, QuotaGroup: group.Name}
		var windows PhoneQuotaWindows
		for _, bucket := range group.Buckets {
			var slot **PhoneLimit
			switch bucket.Window {
			case "5h":
				windows.FiveHours = true
				slot = &quota.FiveHours
			case "weekly":
				windows.Week = true
				slot = &quota.Week
			default:
				continue
			}
			if bucket.Remaining == nil || *bucket.Remaining < 0 || *bucket.Remaining > 1 {
				continue
			}
			used := 100 - *bucket.Remaining*100
			limit := &PhoneLimit{Used: &used}
			if bucket.Reset != nil && !bucket.Reset.IsZero() && bucket.Reset.Unix() > 0 {
				limit.Reset = bucket.Reset.Unix()
			}
			*slot = limit
		}
		if !windows.FiveHours && !windows.Week {
			continue
		}
		quota.QuotaWindows = &windows
		if group.Name == "Gemini Models" {
			return quota
		}
		if first.Updated.IsZero() {
			first = quota
		}
	}
	return first
}
