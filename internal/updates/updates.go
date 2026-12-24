// Package updates checks for published StatHop releases. On Windows it can also
// install one that the maintainer signed, after the user asks for it.
package updates

import (
	"context"
	"crypto/ed25519"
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

// These are variables so that a test build can use a server on the same PC.
var (
	repository = "https://github.com/qthanhfc/StatHop"
	endpoint   = "https://api.github.com/repos/qthanhfc/StatHop/releases/latest"
	// The newest releases of any kind, which is the only list with prereleases.
	betaEndpoint = "https://api.github.com/repos/qthanhfc/StatHop/releases?per_page=20"
)

const maxBody = 1 << 20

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
	// Package is set when StatHop can install the version by itself.
	Package *Package `json:"-"`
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
// With beta, it also offers prereleases.
func Check(ctx context.Context, beta bool) Status {
	return check(ctx, Version, runtime.GOOS, runtime.GOARCH, beta, ReleaseKeys(), newClient())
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

func check(ctx context.Context, current, goos, goarch string, beta bool, keys []ed25519.PublicKey, client *http.Client) Status {
	result := initial(current)
	installed, ok := parseVersion(current)
	if !ok {
		return result
	}
	result.State = Unavailable
	address := endpoint
	if beta {
		address = betaEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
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
	latest, published, ok := newest(body, beta)
	if !ok {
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
		url := AssetURL(latest.Tag, name)
		var size int64
		signed := false
		for _, asset := range latest.Assets {
			if asset.State != "uploaded" || asset.Size <= 0 {
				continue
			}
			switch {
			case asset.Name == name && asset.URL == url:
				result.DownloadURL, size = url, asset.Size
			case asset.Name == name+SignatureSuffix && asset.URL == url+SignatureSuffix:
				signed = true
			}
		}
		if size > 0 && signed && len(keys) > 0 && goos == "windows" {
			result.Package = &Package{Tag: latest.Tag, asset: name, url: url, signatureURL: url + SignatureSuffix, size: size, keys: keys}
		}
	}
	return result
}

// newest picks the release to offer. The beta list can hold drafts, older
// releases and tags from other tools, so every entry is checked.
func newest(body []byte, beta bool) (latest release, published version, ok bool) {
	var releases []release
	if beta {
		if json.Unmarshal(body, &releases) != nil {
			return latest, published, false
		}
	} else {
		var single release
		if json.Unmarshal(body, &single) != nil {
			return latest, published, false
		}
		releases = append(releases, single)
	}
	for _, candidate := range releases {
		number, valid := parseVersion(candidate.Tag)
		if !valid || candidate.Draft || !beta && (candidate.Prerelease || number.pre != "") {
			continue
		}
		if !ok || number.newerThan(published) {
			latest, published, ok = candidate, number, true
		}
	}
	return latest, published, ok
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
	core [3]uint64
	pre  string
}

// Only the vMAJOR.MINOR.PATCH[-prerelease] tags accepted by our build script are
// relevant here. Release candidates trigger a notification only in the beta channel.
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
	result.pre = pre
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

// newerThan follows Semantic Versioning: a release comes after its prereleases.
func (v version) newerThan(other version) bool {
	for i, part := range v.core {
		if part != other.core[i] {
			return part > other.core[i]
		}
	}
	if v.pre == "" || other.pre == "" {
		return v.pre == "" && other.pre != ""
	}
	a, b := strings.Split(v.pre, "."), strings.Split(other.pre, ".")
	for i := range min(len(a), len(b)) {
		if order := comparePre(a[i], b[i]); order != 0 {
			return order > 0
		}
	}
	return len(a) > len(b)
}

// comparePre puts numbers before words and compares numbers by value. Leading
// zeros were refused earlier, so a longer number is a larger one.
func comparePre(a, b string) int {
	if digits(a) != digits(b) {
		if digits(a) {
			return -1
		}
		return 1
	}
	if digits(a) && len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}
