package updates

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func responseClient(code int, body string) *http.Client {
	return &http.Client{Transport: transportFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
}

func TestOnlyNewerStableReleasesTriggerAnUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, installed, published string
		draft, prerelease          bool
		want                       State
	}{
		{name: "patch", installed: "v0.8.1", published: "v0.8.2", want: Available},
		{name: "numeric minor", installed: "v0.9.9", published: "v0.10.0", want: Available},
		{name: "numeric patch", installed: "v0.8.9", published: "v0.8.10", want: Available},
		{name: "major", installed: "v0.99.99", published: "v1.0.0", want: Available},
		{name: "equal", installed: "v0.8.1", published: "v0.8.1", want: Current},
		{name: "no downgrade", installed: "v0.10.0", published: "v0.9.9", want: Current},
		{name: "stable replaces candidate", installed: "v0.8.2-rc.1", published: "v0.8.2", want: Available},
		{name: "first stable StatHop", installed: "v0.9.0-beta.3", published: "v1.0.0", want: Available},
		{name: "future candidate", installed: "v0.9.0-dev", published: "v0.8.2", want: Current},
		{name: "draft", installed: "v0.8.1", published: "v0.8.2", draft: true, want: Unavailable},
		{name: "prerelease flag", installed: "v0.8.1", published: "v0.8.2", prerelease: true, want: Unavailable},
		{name: "prerelease tag", installed: "v0.8.1", published: "v0.8.2-beta.1", want: Unavailable},
		{name: "invalid remote tag", installed: "v0.8.1", published: "v0.8.2/../bad", want: Unavailable},
		{name: "development build", installed: "dev", published: "v0.8.2", want: Development},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(release{Tag: tc.published, Draft: tc.draft, Prerelease: tc.prerelease})
			got := check(context.Background(), tc.installed, "windows", "amd64", false, nil, responseClient(http.StatusOK, string(body)))
			if got.State != tc.want || got.CurrentVersion != tc.installed {
				t.Fatalf("status = %+v, want %s", got, tc.want)
			}
			if tc.want == Available {
				if got.ReleaseURL != repository+"/releases/tag/"+tc.published || got.DownloadURL != got.ReleaseURL+"#assets" {
					t.Fatalf("fallback URLs = %+v", got)
				}
			} else if got.ReleaseURL != "" || got.DownloadURL != "" {
				t.Fatalf("non-update exposes action URLs: %+v", got)
			}
		})
	}
}

func TestDownloadMatchesTheOperatingSystemAndArchitecture(t *testing.T) {
	const tag = "v0.8.2"
	targets := []struct{ goos, goarch, target string }{
		{"windows", "amd64", "windows-x64"},
		{"darwin", "amd64", "macos-x64"},
		{"darwin", "arm64", "macos-arm64"},
		{"linux", "amd64", "linux-x64"},
		{"linux", "arm64", "linux-arm64"},
	}
	var assets []map[string]any
	for _, target := range targets {
		name := "StatHop-" + tag + "-" + target.target + ".zip"
		assets = append(assets, map[string]any{
			"name": name, "state": "uploaded", "size": 42,
			"browser_download_url": repository + "/releases/download/" + tag + "/" + name,
		})
	}
	body, _ := json.Marshal(map[string]any{"tag_name": tag, "assets": assets})
	for _, target := range targets {
		t.Run(target.target, func(t *testing.T) {
			got := check(context.Background(), "v0.8.1", target.goos, target.goarch, false, nil, responseClient(200, string(body)))
			want := repository + "/releases/download/" + tag + "/StatHop-" + tag + "-" + target.target + ".zip"
			if got.State != Available || got.DownloadURL != want {
				t.Fatalf("status = %+v, want %s", got, want)
			}
		})
	}
	got := check(context.Background(), "v0.8.1", "linux", "386", false, nil, responseClient(200, string(body)))
	if got.DownloadURL != got.ReleaseURL+"#assets" {
		t.Fatalf("unknown target should open the asset list: %+v", got)
	}
}

func TestIncompleteOrUntrustedAssetsFallBackToTheRelease(t *testing.T) {
	const name = "StatHop-v0.8.2-windows-x64.zip"
	var official = repository + "/releases/download/v0.8.2/" + name
	for _, tc := range []struct {
		name, url, state string
		size             int
	}{
		{name, "https://outside.example/" + name, "uploaded", 12},
		{name, "javascript:alert(1)", "uploaded", 12},
		{name, official + "?redirect=elsewhere", "uploaded", 12},
		{name, official, "new", 12},
		{name, official, "uploaded", 0},
		{name + ".sha256", official, "uploaded", 12},
	} {
		body, _ := json.Marshal(map[string]any{
			"tag_name": "v0.8.2", "html_url": "https://outside.example/release",
			"assets": []map[string]any{{"name": tc.name, "browser_download_url": tc.url, "state": tc.state, "size": tc.size}},
		})
		got := check(context.Background(), "v0.8.1", "windows", "amd64", false, nil, responseClient(200, string(body)))
		if got.State != Available || got.ReleaseURL != repository+"/releases/tag/v0.8.2" || got.DownloadURL != got.ReleaseURL+"#assets" {
			t.Fatalf("unexpected action URLs: %+v", got)
		}
	}
}

func TestFailuresReturnAnUnavailableStatusWithoutActionURLs(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"rate limited", 403, `{}`},
		{"too many requests", 429, `{}`},
		{"no releases", 404, `{}`},
		{"server failure", 503, `{}`},
		{"malformed", 200, `{`},
		{"trailing JSON", 200, `{"tag_name":"v0.8.2"}{}`},
		{"oversized", 200, strings.Repeat(" ", maxBody+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := check(context.Background(), "v0.8.1", "linux", "amd64", false, nil, responseClient(tc.code, tc.body))
			if got.State != Unavailable || got.ReleaseURL != "" || got.DownloadURL != "" {
				t.Fatalf("status = %+v", got)
			}
		})
	}
}

func TestCheckUsesThePublicEndpointWithoutCredentials(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodGet || req.URL.String() != endpoint || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatalf("unexpected request: %s %s, headers %v", req.Method, req.URL, req.Header)
		}
		if req.Header.Get("User-Agent") != "StatHop/v0.8.1" || req.Header.Get("Accept") != "application/vnd.github+json" {
			t.Fatalf("request headers: %v", req.Header)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v0.8.1"}`))}, nil
	})}
	if got := check(context.Background(), "v0.8.1", "linux", "amd64", false, nil, client); got.State != Current || calls != 1 {
		t.Fatalf("status = %+v, requests = %d", got, calls)
	}
	for _, current := range []string{"dev", "", "v0.8", "v0.08.1"} {
		if got := check(context.Background(), current, "linux", "amd64", false, nil, client); got.State != Development || calls != 1 {
			t.Fatalf("unversioned build made a network request: %+v, calls = %d", got, calls)
		}
	}
}

func TestCheckHonorsApplicationCancellation(t *testing.T) {
	client := newClient()
	client.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if got := check(ctx, "v0.8.1", "linux", "amd64", false, nil, client); got.State != Unavailable {
		t.Fatalf("cancelled check: %+v", got)
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("followed redirect")
		}
		http.Redirect(w, r, "/redirected", http.StatusFound)
	}))
	defer server.Close()
	res, err := newClient().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("redirect status = %d", res.StatusCode)
	}
}

func TestVersionTagsRejectInvalidNumbersAndSuffixes(t *testing.T) {
	for _, tag := range []string{"v0.0.0", "v1.20.300", "v0.8.2-rc.1", "v0.8.2-dev-build"} {
		if _, ok := parseVersion(tag); !ok {
			t.Errorf("valid tag rejected: %q", tag)
		}
	}
	for _, tag := range []string{"", "dev", "1.2.3", "v1.2", "v1.2.3.4", "v01.2.3", "v1.+2.3", "v1.2.3-", "v1.2.3-rc..1", "v1.2.3-01", "v1.2.3-<script>", "v18446744073709551616.0.0"} {
		if _, ok := parseVersion(tag); ok {
			t.Errorf("invalid tag accepted: %q", tag)
		}
	}
}

func TestBetaChannelOffersTheNewestPublishedVersion(t *testing.T) {
	list := func(tags ...string) string {
		releases := []release{{Tag: "v9.0.0", Draft: true}, {Tag: "mic-v3"}}
		for _, tag := range tags {
			releases = append(releases, release{Tag: tag, Prerelease: strings.Contains(tag, "-")})
		}
		body, _ := json.Marshal(releases)
		return string(body)
	}
	for _, tc := range []struct {
		installed, want string
		state           State
		tags            []string
	}{
		{"v0.8.3", "v0.9.0-beta.10", Available, []string{"v0.9.0-beta.9", "v0.9.0-beta.10", "v0.8.3", "v0.9.0-beta.2"}},
		{"v0.9.0-beta.2", "v0.9.0", Available, []string{"v0.9.0-rc.1", "v0.9.0", "v0.9.0-beta.10"}},
		{"v0.9.0-beta.3", "v1.0.0", Available, []string{"v1.0.0", "v0.9.0-beta.3", "v0.8.3"}},
		{"v0.9.0-beta.2", "v0.9.0-rc.1", Available, []string{"v0.9.0-rc.1"}},
		{"v0.9.0-beta", "v0.9.0-beta.1", Available, []string{"v0.9.0-beta.1"}},
		{"v0.9.0", "v0.9.0", Current, []string{"v0.9.0", "v0.9.0-rc.1"}},
		{"v0.9.0-rc.1", "v0.9.0-1", Current, []string{"v0.9.0-1"}},
		{"v0.9.0", "", Unavailable, nil},
	} {
		client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != betaEndpoint {
				t.Fatal(r.URL)
			}
			return responseClient(200, list(tc.tags...)).Transport.RoundTrip(r)
		})}
		got := check(context.Background(), tc.installed, "windows", "amd64", true, nil, client)
		if got.State != tc.state || got.LatestVersion != tc.want {
			t.Errorf("%s with %v: %+v", tc.installed, tc.tags, got)
		}
	}
	if got := check(context.Background(), "v0.8.3", "windows", "amd64", true, nil, responseClient(200, `{"tag_name":"v0.9.0"}`)); got.State != Unavailable {
		t.Fatal(got)
	}
}
