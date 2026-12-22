package overview

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestAdditionalAISourceReadsUsageWithoutFollowingRedirects(t *testing.T) {
	var followed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Error("usage collection must be read only")
		}
		switch r.URL.Path {
		case "/usage":
			_, _ = w.Write([]byte(`{"todayTokens":0,"week":{"remaining":75,"reset":"2026-12-25T12:00:00Z"}}`))
		case "/limit":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/redirect":
			http.Redirect(w, r, "/another", http.StatusFound)
		default:
			followed.Store(true)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	usage, err := ReadAdditionalAIUsage(ctx, AISourceAPI, server.URL+"/usage", nil)
	if err != nil || usage.TodayTokens == nil || *usage.TodayTokens != 0 || usage.Week.Remaining == nil || *usage.Week.Remaining != 75 || usage.Week.Reset == nil {
		t.Fatalf("usage = %+v, %v", usage, err)
	}
	if _, err := ReadAdditionalAIUsage(ctx, AISourceAPI, server.URL+"/limit", nil); !errors.Is(err, ErrAISourceLimit) {
		t.Fatalf("rate limit = %v", err)
	}
	if _, err := ReadAdditionalAIUsage(ctx, AISourceAPI, server.URL+"/redirect", nil); !errors.Is(err, ErrSourceRead) || followed.Load() {
		t.Fatalf("redirect = %v, followed = %t", err, followed.Load())
	}
	if _, err := ReadAdditionalAIUsage(ctx, AISourceAPI, server.URL+"/usage", []byte("secret")); !errors.Is(err, ErrSourceRead) {
		t.Fatalf("expected plaintext requests with a Bearer token to be rejected, got %v", err)
	}
}

func TestAdditionalAIFileAndOpenRouterMetrics(t *testing.T) {
	file := filepath.Join(t.TempDir(), "usage.json")
	if err := os.WriteFile(file, []byte("\ufeff"+`{"fiveHours":{"remaining":0},"requestsToday":5}`), 0600); err != nil {
		t.Fatal(err)
	}
	usage, err := ReadAdditionalAIUsage(context.Background(), AISourceFile, file, nil)
	if err != nil || usage.FiveHours.Remaining == nil || *usage.FiveHours.Remaining != 0 || usage.RequestsToday == nil || *usage.RequestsToday != 5 {
		t.Fatalf("file usage = %+v, %v", usage, err)
	}
	usage, err = decodeOpenRouterUsage([]byte(`{"data":{"label":"not needed","usage_daily":0,"usage_weekly":2.5,"limit":10,"limit_remaining":7.5}}`))
	if err != nil || usage.Plan != "" || usage.SpentTodayUSD == nil || *usage.SpentTodayUSD != 0 || usage.RemainingUSD == nil || *usage.RemainingUSD != 7.5 || usage.Week.Remaining != nil {
		t.Fatalf("OpenRouter usage = %+v, %v", usage, err)
	}
	for _, input := range []string{`{}`, `{"tokens":8}`, `{"week":{"remaining":101}}`, `{"requestsToday":-1}`} {
		if _, err := decodeAdditionalAIUsage([]byte(input)); !errors.Is(err, ErrAISourceFormat) {
			t.Errorf("accepted unsupported usage document %s", input)
		}
	}
}
