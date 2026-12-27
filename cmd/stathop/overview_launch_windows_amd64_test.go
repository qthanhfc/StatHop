package main

import (
	"strings"
	"testing"
)

func TestOverviewClaudeChildEnvironment(t *testing.T) {
	origin := []string{"PATH=C:\\tools", "USERNAME=demo"}
	got, err := overviewClaudeEnv(origin, "http://127.0.0.1:12345/test/v1/metrics")
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(got, "\n")
	for _, v := range []string{"OTEL_LOGS_EXPORTER=none", "OTEL_TRACES_EXPORTER=none", "OTEL_METRIC_EXPORT_INTERVAL=15000", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT=http://127.0.0.1:12345/test/v1/metrics"} {
		if !strings.Contains(all, v) {
			t.Fatalf("missing %q", v)
		}
	}
	if len(origin) != 2 {
		t.Fatal("parent env was modified")
	}
	if _, err = overviewClaudeEnv([]string{"otel_exporter_otlp_endpoint=https://managed.invalid"}, "ignored"); err == nil {
		t.Fatal("managed exporter must not be replaced")
	}
}
