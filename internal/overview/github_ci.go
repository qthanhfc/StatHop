package overview

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	ErrGitHubAccess = errors.New("GitHub repository or Actions access is unavailable")
	ErrGitHubLimit  = errors.New("GitHub API rate limit reached")
	ErrSourceRead   = errors.New("could not read source")
	repoName        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)
	githubClient    = &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.Host != "api.github.com" || len(via) >= 3 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
)

type GitHubRun struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Branch     string    `json:"head_branch"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	Created    time.Time `json:"created_at"`
}

func NormalizeGitHubRepo(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil && u.IsAbs() {
		if u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return ""
		}
		input = strings.Trim(u.Path, "/")
	}
	input = strings.TrimSuffix(input, ".git")
	_, repo, _ := strings.Cut(input, "/")
	if !repoName.MatchString(input) || repo == "." || repo == ".." {
		return ""
	}
	return input
}

func ReadGitHubCI(ctx context.Context, repo, branch string) ([]GitHubRun, error) {
	if repo = NormalizeGitHubRepo(repo); repo == "" {
		return nil, ErrGitHubAccess
	}
	query := url.Values{"per_page": {"4"}}
	if branch != "" {
		query.Set("branch", branch)
	}
	endpoint := "repos/" + repo + "/actions/runs?" + query.Encode()
	data, err := githubRunsHTTP(ctx, githubClient, "https://api.github.com/"+endpoint)
	if errors.Is(err, ErrGitHubAccess) || errors.Is(err, ErrGitHubLimit) {
		// GitHub CLI can use the PC's existing login for a private repository.
		if authenticated, authErr := githubRunsCLI(ctx, endpoint); authErr == nil {
			data, err = authenticated, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return decodeGitHubRuns(data)
}

func githubRunsHTTP(ctx context.Context, client *http.Client, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrSourceRead
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrSourceRead
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return readUtilityBody(resp.Body, 512<<10)
	case http.StatusTooManyRequests:
		return nil, ErrGitHubLimit
	case http.StatusForbidden:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" {
			return nil, ErrGitHubLimit
		}
		return nil, ErrGitHubAccess
	case http.StatusUnauthorized, http.StatusNotFound:
		return nil, ErrGitHubAccess
	}
	return nil, ErrSourceRead
}

func githubRunsCLI(ctx context.Context, endpoint string) ([]byte, error) {
	cli, err := exec.LookPath("gh")
	if err != nil {
		return nil, ErrGitHubAccess
	}
	cmd := exec.CommandContext(ctx, cli, "api", "--hostname", "github.com", "--method", "GET", endpoint,
		"-H", "Accept: application/vnd.github+json", "-H", "X-GitHub-Api-Version: 2026-03-10")
	configureCommand(cmd)
	cmd.Env = append(cmd.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, ErrGitHubAccess
	}
	data, readErr := readUtilityBody(stdout, 512<<10)
	if readErr != nil {
		_ = cmd.Process.Kill()
	}
	if err := cmd.Wait(); err != nil || readErr != nil {
		return nil, ErrGitHubAccess
	}
	return data, nil
}

func decodeGitHubRuns(data []byte) ([]GitHubRun, error) {
	var result struct {
		Runs []GitHubRun `json:"workflow_runs"`
	}
	if json.Unmarshal(data, &result) != nil || result.Runs == nil {
		return nil, ErrSourceRead
	}
	runs := make([]GitHubRun, 0, min(len(result.Runs), 4))
	for _, run := range result.Runs {
		if run.ID <= 0 || run.Created.IsZero() {
			continue
		}
		run.Name = utilityText(run.Name)
		run.Branch = utilityText(run.Branch)
		runs = append(runs, run)
		if len(runs) == 4 {
			break
		}
	}
	return runs, nil
}

func readUtilityBody(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, ErrSourceRead
	}
	return data, nil
}

func utilityText(raw string) string {
	text := strings.Join(strings.Fields(raw), " ")
	if chars := []rune(text); len(chars) > 160 {
		return string(chars[:159]) + "…"
	}
	return text
}
