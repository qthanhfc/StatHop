package overview

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func ReadLocalClaudePhoneAI(ctx context.Context, now time.Time) (quota, sessionUsage PhoneUsage) {
	var sessions []string
	var desktopOrg string
	if config, err := os.UserConfigDir(); err == nil {
		claude := filepath.Join(config, "Claude")
		var desktop struct {
			Organization string `json:"lastActiveOrgUuid"`
		}
		if readPhoneJSON(filepath.Join(claude, "config.json"), 512<<10, &desktop) {
			desktopOrg = desktop.Organization
		}
		quota = readClaudeDesktopQuota(filepath.Join(claude, "plan-usage-history.json"), desktopOrg, now)
		sessions = append(sessions, filepath.Join(claude, "local-agent-mode-sessions"))
	}
	if config := os.Getenv("CLAUDE_CONFIG_DIR"); filepath.IsAbs(config) {
		sessions = append(sessions, filepath.Join(config, "projects"))
	} else if home, err := os.UserHomeDir(); err == nil {
		sessions = append(sessions, filepath.Join(home, ".claude", "projects"))
	}
	logCtx, done := context.WithTimeout(ctx, 3*time.Second)
	sessionUsage = readClaudeSessionUsage(logCtx, sessions, now)
	done()
	if cli := locateClaudeUsageCLI(); cli != "" {
		cliCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		usage := readClaudeCLIUsage(cliCtx, cli, desktopOrg)
		cancel()
		usage.fillMissing(quota)
		quota = usage
	}
	return quota, sessionUsage
}

// ReadDesktopClaudeAlertQuota uses the exact active Desktop organization and
// cache. It never launches a Claude session or sends a prompt.
func ReadDesktopClaudeAlertQuota(now time.Time) PhoneUsage {
	config, err := os.UserConfigDir()
	if err != nil {
		return PhoneUsage{}
	}
	home := filepath.Join(config, "Claude")
	var active struct {
		Organization string `json:"lastActiveOrgUuid"`
	}
	if !readPhoneJSON(filepath.Join(home, "config.json"), 512<<10, &active) || active.Organization == "" {
		return PhoneUsage{}
	}
	return readClaudeDesktopQuota(filepath.Join(home, "plan-usage-history.json"), active.Organization, now)
}

func ReadLocalAntigravityPhoneAI(ctx context.Context) PhoneUsage {
	cli := locateAntigravity()
	if cli == "" {
		return PhoneUsage{}
	}
	cliCtx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	return readAntigravityQuota(cliCtx, cli, time.Now())
}

func locateClaudeUsageCLI() string {
	if file, err := exec.LookPath("claude.exe"); err == nil && filepath.IsAbs(file) {
		return file
	}
	if home, err := os.UserHomeDir(); err == nil {
		file := filepath.Join(home, ".local", "bin", "claude.exe")
		if item, err := os.Stat(file); err == nil && item.Mode().IsRegular() {
			return file
		}
	}
	return ""
}

func readClaudeCLIUsage(ctx context.Context, cli, desktopOrg string) PhoneUsage {
	env := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "ANTHROPIC_") || strings.HasPrefix(key, "CLAUDE_CODE_USE_") ||
			key == "CLAUDE_CODE_OAUTH_TOKEN" || key == "TZ" || key == "LANG" || key == "LC_ALL" {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "TZ=UTC", "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8")
	userConfig, err := os.UserConfigDir()
	if err != nil {
		return PhoneUsage{}
	}
	run := func(args ...string) []byte {
		cmd := exec.CommandContext(ctx, cli, args...)
		cmd.Dir, cmd.Env = userConfig, env
		cmd.WaitDelay = time.Second
		configureCommand(cmd)
		result, err := cmd.Output()
		if err != nil || len(result) > 64<<10 {
			return nil
		}
		return result
	}
	var account claudeCLIAccount
	if json.Unmarshal(run("auth", "status"), &account) != nil || !account.matches(desktopOrg) {
		return PhoneUsage{}
	}
	result := run("--print", "--output-format", "json", "--no-session-persistence", "--strict-mcp-config",
		"--setting-sources", "project", "--settings", `{"disableAllHooks":true}`, "/usage")
	now := time.Now()
	usage := parseClaudeCLIUsage(result, now)
	usage.Plan = account.plan()
	return usage
}

func locateAntigravity() string {
	if dir := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(dir) {
		path := filepath.Join(dir, "agy", "bin", "agy.exe")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	if path, err := exec.LookPath("agy.exe"); err == nil && filepath.IsAbs(path) {
		return path
	}
	return ""
}
