// Package updates checks for published StatHop releases. It never downloads
// or replaces the running executable.
package updates

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Version is set by scripts/build.ps1 using the release tag. Source builds
// without a version do not check for updates or pretend to be a released build.
var Version = "dev"

const (
	repository = "https://github.com/qthanhfc/StatHop"
	endpoint   = "https://api.github.com/repos/qthanhfc/StatHop/releases/latest"
	maxBody    = 1 << 20
)

type State string

const (
	Checking    State = "checking"
	Available   State = "available"
	Current     State = "current"
	Unavailable State = "unavailable"
	Development State = "development"
)

type Status struct {
	State          State  `json:"state"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
}

func Initial() Status {
	return initial(Version)
}

func initial(current string) Status {
	state := Checking
	if _, ok := parseVersion(current); !ok {
		state = Development
	}
	return Status{State: state, CurrentVersion: current}
}

// Check performs one bounded request. Call it in a background goroutine with the
// application's lifetime context, rather than on a UI thread or a polling route.
func Check(ctx context.Context) Status {
	return check(ctx, Version, runtime.GOOS, runtime.GOARCH, newClient())
}

func newClient() *http.Client {
	return &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type release struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name  string `json:"name"`
		URL   string `json:"browser_download_url"`
		State string `json:"state"`
		Size  int64  `json:"size"`
	} `json:"assets"`
}

func check(ctx context.Context, current, goos, goarch string, client *http.Client) Status {
	result := initial(current)
	installed, ok := parseVersion(current)
	if !ok {
		return result
	}
	result.State = Unavailable
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return result
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	req.Header.Set("User-Agent", "StatHop/"+current)
	res, err := client.Do(req)
	if err != nil {
		return result
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return result
	}
	var latest release
	if json.Unmarshal(body, &latest) != nil || latest.Draft || latest.Prerelease {
		return result
	}
	published, ok := parseVersion(latest.Tag)
	if !ok || published.prerelease {
		return result
	}
	result.State, result.LatestVersion = Current, latest.Tag
	if !published.newerThan(installed) {
		return result
	}
	result.State = Available
	// Build canonical links from a validated tag rather than trusting URLs or
	// markup supplied in release notes. Nothing in this response is executed.
	result.ReleaseURL = repository + "/releases/tag/" + latest.Tag
	result.DownloadURL = result.ReleaseURL + "#assets"
	name := assetName(latest.Tag, goos, goarch)
	if name != "" {
		url := repository + "/releases/download/" + latest.Tag + "/" + name
		for _, asset := range latest.Assets {
			if asset.Name == name && asset.URL == url && asset.State == "uploaded" && asset.Size > 0 {
				result.DownloadURL = url
				break
			}
		}
	}
	return result
}

func assetName(tag, goos, goarch string) string {
	var target string
	switch goos + "/" + goarch {
	case "windows/amd64":
		target = "windows-x64"
	case "darwin/amd64":
		target = "macos-x64"
	case "darwin/arm64":
		target = "macos-arm64"
	case "linux/amd64":
		target = "linux-x64"
	case "linux/arm64":
		target = "linux-arm64"
	default:
		return ""
	}
	return "StatHop-" + tag + "-" + target + ".zip"
}

type version struct {
	core       [3]uint64
	prerelease bool
}

// Only the vMAJOR.MINOR.PATCH[-prerelease] tags accepted by our build script are
// relevant here. Release candidates never trigger a stable-update notification.
func parseVersion(tag string) (version, bool) {
	var result version
	if !strings.HasPrefix(tag, "v") {
		return result, false
	}
	core, pre, hasPre := strings.Cut(tag[1:], "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return result, false
	}
	for i, part := range parts {
		if !digits(part) || len(part) > 1 && part[0] == '0' {
			return result, false
		}
		number, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return result, false
		}
		result.core[i] = number
	}
	if hasPre {
		for _, part := range strings.Split(pre, ".") {
			if part == "" || digits(part) && len(part) > 1 && part[0] == '0' {
				return result, false
			}
			for _, ch := range part {
				if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '-') {
					return result, false
				}
			}
		}
	}
	result.prerelease = hasPre
	return result, true
}

func digits(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// The published candidate is always stable, so only the numeric core and the
// installed build's prerelease flag affect this comparison.
func (v version) newerThan(installed version) bool {
	for i, part := range v.core {
		if part != installed.core[i] {
			return part > installed.core[i]
		}
	}
	return !v.prerelease && installed.prerelease
}
