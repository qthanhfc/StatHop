package overview

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGitHubCISourceRunsAndErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Error("expected the GitHub Actions read API")
		}
		switch r.URL.Path {
		case "/runs":
			_, _ = w.Write([]byte(`{"workflow_runs":[{"id":42,"name":"Verify\nCI","head_branch":"main","status":"completed","conclusion":"success","created_at":"2026-12-21T08:00:00Z"}]}`))
		case "/rate":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	data, err := githubRunsHTTP(context.Background(), server.Client(), server.URL+"/runs")
	if err != nil {
		t.Fatal(err)
	}
	runs, err := decodeGitHubRuns(data)
	if err != nil || len(runs) != 1 || runs[0].ID != 42 || runs[0].Name != "Verify CI" || runs[0].Conclusion != "success" {
		t.Fatalf("unexpected GitHub runs: %+v, %v", runs, err)
	}
	for path, expected := range map[string]error{"/rate": ErrGitHubLimit, "/missing": ErrGitHubAccess} {
		if _, err := githubRunsHTTP(context.Background(), server.Client(), server.URL+path); !errors.Is(err, expected) {
			t.Errorf("%s = %v, want %v", path, err, expected)
		}
	}
	if empty, err := decodeGitHubRuns([]byte(`{"workflow_runs":[]}`)); err != nil || len(empty) != 0 {
		t.Fatalf("empty repo response: %v, %v", empty, err)
	}
	for input, expected := range map[string]string{
		"octo/my-repo": "octo/my-repo", "https://github.com/octo/my-repo.git/": "octo/my-repo",
		"https://example.org/octo/my-repo": "", "octo/../my-repo": "", "octo/..": "",
	} {
		if got := NormalizeGitHubRepo(input); got != expected {
			t.Errorf("%q normalized to %q, want %q", input, got, expected)
		}
	}
}
