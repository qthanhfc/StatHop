package overview

import (
	"context"
	"os"
	"testing"
)

// This read-only smoke test is opt-in: it uses the signed-in CLI account.
func TestCodexLiveRead(t *testing.T) {
	if os.Getenv("SYNCVOICE_TEST_CODEX_USAGE") != "1" {
		t.Skip("requires an explicitly authorized Codex CLI account read")
	}
	p, err := LocateCodex()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadCodex(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("quota available: %t, account tokens available: %t", got.Primary != nil || got.Secondary != nil, got.Lifetime != nil || len(got.Daily) > 0)
}
