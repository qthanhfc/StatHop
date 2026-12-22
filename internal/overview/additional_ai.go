package overview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	AISourceOpenRouter = "openrouter"
	AISourceAPI        = "api"
	AISourceFile       = "file"
	openRouterKeyURL   = "https://openrouter.ai/api/v1/key"
)

var (
	ErrAISourceFormat = errors.New("AI usage response does not contain supported metrics")
	ErrAISourceAuth   = errors.New("AI usage source denied access")
	ErrAISourceLimit  = errors.New("AI usage source rate limited the request")
	ErrAISourceFile   = errors.New("AI usage file is unavailable")
	aiUsageClient     = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
)

type AdditionalAIQuota struct {
	Remaining *float64   `json:"remaining,omitempty"`
	Reset     *time.Time `json:"reset,omitempty"`
}

type AdditionalAIUsage struct {
	Plan          string            `json:"plan,omitempty"`
	FiveHours     AdditionalAIQuota `json:"fiveHours"`
	Week          AdditionalAIQuota `json:"week"`
	TodayTokens   *int64            `json:"todayTokens,omitempty"`
	WeekTokens    *int64            `json:"weekTokens,omitempty"`
	RequestsToday *int64            `json:"requestsToday,omitempty"`
	SpentTodayUSD *float64          `json:"spentTodayUSD,omitempty"`
	SpentWeekUSD  *float64          `json:"spentWeekUSD,omitempty"`
	LimitUSD      *float64          `json:"limitUSD,omitempty"`
	RemainingUSD  *float64          `json:"remainingUSD,omitempty"`
}

// A remote source must use HTTPS. Loopback HTTP supports a local collector.
// Credentials belong in the separate Bearer token field, never in the URL.
func AIUsageURL(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil
	}
	if u.Scheme == "https" {
		return u
	}
	address, err := netip.ParseAddr(u.Hostname())
	if u.Scheme == "http" && (strings.EqualFold(u.Hostname(), "localhost") || err == nil && address.IsLoopback()) {
		return u
	}
	return nil
}

func ReadAdditionalAIUsage(ctx context.Context, kind, source string, key []byte) (AdditionalAIUsage, error) {
	const maxUsageBody = 128 << 10
	if kind == AISourceFile {
		f, err := os.Open(source)
		if err != nil {
			return AdditionalAIUsage{}, ErrAISourceFile
		}
		defer f.Close()
		if stat, err := f.Stat(); err != nil || !stat.Mode().IsRegular() {
			return AdditionalAIUsage{}, ErrAISourceFile
		}
		data, err := readUtilityBody(f, maxUsageBody)
		if err != nil {
			return AdditionalAIUsage{}, err
		}
		return decodeAdditionalAIUsage(data)
	}
	if kind == AISourceOpenRouter {
		source = openRouterKeyURL
	}
	u := AIUsageURL(source)
	if u == nil || (kind != AISourceOpenRouter && kind != AISourceAPI) || len(key) > 0 && u.Scheme != "https" {
		return AdditionalAIUsage{}, ErrSourceRead
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return AdditionalAIUsage{}, ErrSourceRead
	}
	req.Header.Set("Accept", "application/json")
	if len(key) > 0 {
		req.Header.Set("Authorization", "Bearer "+string(key))
	}
	resp, err := aiUsageClient.Do(req)
	if err != nil {
		return AdditionalAIUsage{}, ErrSourceRead
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return AdditionalAIUsage{}, ErrAISourceAuth
	case http.StatusTooManyRequests:
		return AdditionalAIUsage{}, ErrAISourceLimit
	default:
		return AdditionalAIUsage{}, ErrSourceRead
	}
	data, err := readUtilityBody(resp.Body, maxUsageBody)
	if err != nil {
		return AdditionalAIUsage{}, err
	}
	if kind == AISourceOpenRouter {
		return decodeOpenRouterUsage(data)
	}
	return decodeAdditionalAIUsage(data)
}

func decodeAdditionalAIUsage(data []byte) (AdditionalAIUsage, error) {
	var usage AdditionalAIUsage
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &usage); err != nil {
		return AdditionalAIUsage{}, ErrAISourceFormat
	}
	usage.Plan = utilityText(usage.Plan)
	for _, quota := range []*AdditionalAIQuota{&usage.FiveHours, &usage.Week} {
		if quota.Remaining != nil && !(*quota.Remaining >= 0 && *quota.Remaining <= 100) {
			return AdditionalAIUsage{}, ErrAISourceFormat
		}
		if quota.Reset != nil && (quota.Reset.Year() < 2000 || quota.Reset.Year() > 9999) {
			return AdditionalAIUsage{}, ErrAISourceFormat
		}
	}
	for _, value := range []*int64{usage.TodayTokens, usage.WeekTokens, usage.RequestsToday} {
		if value != nil && (*value < 0 || *value > 1<<53-1) {
			return AdditionalAIUsage{}, ErrAISourceFormat
		}
	}
	return checkedAIUsage(usage)
}

func checkedAIUsage(usage AdditionalAIUsage) (AdditionalAIUsage, error) {
	for _, value := range []*float64{usage.SpentTodayUSD, usage.SpentWeekUSD, usage.LimitUSD, usage.RemainingUSD} {
		if value != nil && (*value < 0 || math.IsInf(*value, 0) || math.IsNaN(*value)) {
			return AdditionalAIUsage{}, ErrAISourceFormat
		}
	}
	if usage.FiveHours.Remaining == nil && usage.Week.Remaining == nil && usage.TodayTokens == nil && usage.WeekTokens == nil &&
		usage.RequestsToday == nil && usage.SpentTodayUSD == nil && usage.SpentWeekUSD == nil && usage.LimitUSD == nil && usage.RemainingUSD == nil {
		return AdditionalAIUsage{}, ErrAISourceFormat
	}
	return usage, nil
}

func decodeOpenRouterUsage(data []byte) (AdditionalAIUsage, error) {
	var reply struct {
		Data struct {
			Today     *float64 `json:"usage_daily"`
			Week      *float64 `json:"usage_weekly"`
			Limit     *float64 `json:"limit"`
			Remaining *float64 `json:"limit_remaining"`
		}
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return AdditionalAIUsage{}, ErrAISourceFormat
	}
	return checkedAIUsage(AdditionalAIUsage{SpentTodayUSD: reply.Data.Today, SpentWeekUSD: reply.Data.Week,
		LimitUSD: reply.Data.Limit, RemainingUSD: reply.Data.Remaining})
}
