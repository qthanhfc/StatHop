package overview

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

type Limit struct {
	Used    *float64 `json:"usedPercent"`
	Minutes int      `json:"windowDurationMins"`
	Reset   int64    `json:"resetsAt"`
}
type limits struct {
	Primary, Secondary *Limit
	PlanType           string
}
type Codex struct {
	Primary, Secondary *Limit
	Lifetime           *int64
	Daily              []Daily
	Plan               string
	Updated            time.Time
}
type Daily struct {
	StartDate string
	Tokens    *int64
}
type request struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}
type response struct {
	ID     int
	Result json.RawMessage
	Error  json.RawMessage
}

func rpc(in io.Writer, scan *bufio.Scanner, id int, method string, params any, result any) error {
	if err := json.NewEncoder(in).Encode(request{id, method, params}); err != nil {
		return err
	}
	for scan.Scan() {
		var msg response
		if json.Unmarshal(scan.Bytes(), &msg) != nil || msg.ID != id {
			continue
		}
		if len(msg.Error) > 0 && string(msg.Error) != "null" {
			return fmt.Errorf("%s unavailable", method)
		}
		return json.Unmarshal(msg.Result, result)
	}
	if err := scan.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

// ReadCodex only uses documented read operations. It neither starts an AI turn
// nor reads authentication files, history, or prompts.
func ReadCodex(ctx context.Context, executable string) (Codex, error) {
	var out Codex
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "app-server", "--listen", "stdio://")
	configureCommand(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return out, err
	}
	defer in.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return out, err
	}
	if err = cmd.Start(); err != nil {
		return out, err
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 8192), 1<<20)
	var initialized any
	if err = rpc(in, scan, 1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "syncvoice", "version": "0.1.0"}}, &initialized); err != nil {
		return out, err
	}
	if err = json.NewEncoder(in).Encode(map[string]string{"method": "initialized"}); err != nil {
		return out, err
	}
	var q struct {
		RateLimits          limits
		RateLimitsByLimitID map[string]limits
	}
	if rpc(in, scan, 2, "account/rateLimits/read", nil, &q) == nil {
		l, ok := q.RateLimitsByLimitID["codex"]
		if !ok {
			l = q.RateLimits
		}
		out.Primary, out.Secondary = l.Primary, l.Secondary
		out.Plan = codexPlan(l.PlanType)
	}
	if out.Plan == "" {
		// Some plans have no limits to report. Only the plan is read here.
		var account struct{ Account struct{ PlanType string } }
		if rpc(in, scan, 4, "account/read", map[string]bool{"refreshToken": false}, &account) == nil {
			out.Plan = codexPlan(account.Account.PlanType)
		}
	}
	var u struct {
		Summary           struct{ LifetimeTokens *int64 }
		DailyUsageBuckets []Daily
	}
	if rpc(in, scan, 3, "account/usage/read", nil, &u) == nil {
		out.Lifetime, out.Daily = u.Summary.LifetimeTokens, u.DailyUsageBuckets
	}
	if out.Primary == nil && out.Secondary == nil && out.Lifetime == nil && len(out.Daily) == 0 && out.Plan == "" {
		return out, errors.New("Codex usage is unavailable")
	}
	out.Updated = time.Now()
	return out, nil
}

// codexPlan turns the plan of a ChatGPT account into the name on its invoice. A
// Business seat still has the plan's earlier name, Team.
func codexPlan(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	switch id {
	case "", "unknown", "guest":
		return ""
	case "team", "business", "self_serve_business_prolite", "self_serve_business_usage_based":
		return "Business"
	case "enterprise", "enterprise_cbp_usage_based", "enterprise_cbp_automation", "ent26", "hc":
		return "Enterprise"
	case "prolite":
		return "Pro"
	case "promax":
		return "Pro Max"
	case "edu", "education":
		return "Edu"
	}
	// Show a plan that is newer than StatHop by its own name.
	words := strings.FieldsFunc(id, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	name := strings.Join(words, " ")
	if len(name) > 40 {
		return ""
	}
	return name
}
