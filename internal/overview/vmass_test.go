package overview

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVMASSLocalReader(t *testing.T) {
	n := time.Now().Unix()
	round := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.FormValue("query")
		if r.Method != "POST" || r.URL.Path != "/api/v1/query" || !strings.Contains(query, `mountpoint="/data"`) ||
			!strings.Contains(query, vmassClockQuery) || !strings.Contains(query, `[2m] offset 17m`) {
			t.Error("unexpected query")
		}
		round++
		if round == 2 {
			http.Redirect(w, r, "https://example.invalid/", http.StatusFound)
			return
		}
		var rows []map[string]any
		for k, v := range map[string]string{
			"health": "1", "age": "3", "cpu": "25", "cpu-1": "12", "cpu-2": "8", "cpu-4": "72", "memoryTotal": "100", "memoryAvailable": "30",
			"uptime": "1000", "down": "0", "load1": "0.82", "diskTotal": "160", "diskFree": "99",
			"probeAge": "30", "ping": "0.024", "nginx": "1", "postgres": "0",
		} {
			rows = append(rows, map[string]any{"metric": map[string]string{"sv_metric": k, "instance": "vmass"}, "value": []any{n, v}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": rows}})
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	p, err := ParseVPSTunnelPort(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadVMASSMount(context.Background(), p, "/data")
	if err != nil || got.CPU == nil || *got.CPU != 25 || got.MemoryUsed != 70 || got.Down == nil || *got.Down != 0 || got.Up != nil {
		t.Fatalf("%+v: %v", got, err)
	}
	if got.Disk == nil || got.Disk.Used != 61 || got.Load[0] == nil || *got.Load[0] != 0.82 ||
		got.PingMS == nil || *got.PingMS != 24 || got.Services == nil || got.Services.Nginx == nil ||
		*got.Services.Nginx != 1 || got.Services.Postgres == nil || *got.Services.Postgres != 0 {
		t.Fatalf("dashboard metrics = %+v", got)
	}
	var snapshot struct{ CPUHistory []float64 }
	encoded, _ := json.Marshal(got)
	if err := json.Unmarshal(encoded, &snapshot); err != nil || !slices.Equal(snapshot.CPUHistory, []float64{8, 12, 25}) {
		t.Fatalf("first snapshot history = %v, want [8 12 25]", snapshot.CPUHistory)
	}
	if _, err = ReadVMASSMount(context.Background(), p, "/data"); err == nil {
		t.Fatal("redirect followed")
	}
}

func TestVMASSUsesPrometheusQueryClock(t *testing.T) {
	now := time.Now()
	server := now.Add(81 * time.Second).Unix()
	row := func(metric, host, value string) vmassResult {
		return vmassResult{
			Metric: map[string]string{"sv_metric": metric, "instance": host},
			Value:  []json.RawMessage{json.RawMessage(fmt.Sprint(server)), json.RawMessage(fmt.Sprintf("%q", value))},
		}
	}
	rows := []vmassResult{
		row("serverTime", "", fmt.Sprint(server)),
		row("health", "vmass", "1"),
		row("age", "vmass", "12"),
		row("cpu", "vmass", "42"),
		row("cpuSampleTime", "vmass", fmt.Sprint(server-10)),
	}
	got, err := parseVMASS(rows, now)
	if err != nil || got.CPU == nil || *got.CPU != 42 || !got.Updated.Equal(now) || !got.CPUSampleAt.Equal(now.Add(-10*time.Second)) || got.CPUSampleID != (server-10)*1000 {
		t.Fatalf("reading with a VPS clock ahead of the PC: %+v, %v", got, err)
	}
	rows[2] = row("age", "vmass", "94")
	if _, err := parseVMASS(rows, now); err == nil {
		t.Fatal("stale exporter data accepted")
	}
}

func TestVMASSQueriesRootDiskByDefault(t *testing.T) {
	req, err := newVMASSRequest(context.Background(), "127.0.0.1:9090", "")
	if err != nil {
		t.Fatal(err)
	}
	query := req.FormValue("query")
	for _, fragment := range []string{`mountpoint="/"`, "node_filesystem_size_bytes", "node_filesystem_free_bytes"} {
		if !strings.Contains(query, fragment) {
			t.Errorf("missing default disk query fragment %q", fragment)
		}
	}
}
func TestVMASSRejectsOldOrAmbiguousReports(t *testing.T) {
	now := time.Now()
	row := func(metric, host, s string, ts int64) vmassResult {
		return vmassResult{Metric: map[string]string{"sv_metric": metric, "instance": host}, Value: []json.RawMessage{json.RawMessage(fmt.Sprint(ts)), json.RawMessage(fmt.Sprintf("%q", s))}}
	}
	for _, r := range [][]vmassResult{
		{row("health", "one", "1", now.Unix()-300), row("age", "one", "3", now.Unix())},
		{row("health", "one", "1", now.Unix()), row("health", "two", "1", now.Unix()), row("age", "one", "3", now.Unix())},
		{row("health", "one", "1", now.Unix()), row("age", "one", "150", now.Unix())},
	} {
		if _, e := parseVMASS(r, now); e == nil {
			t.Fatal("old or ambiguous metrics accepted")
		}
	}
	for _, x := range []string{"80", "localhost:9090", "0", "65536"} {
		if _, e := ParseVPSTunnelPort(x); e == nil {
			t.Fatalf("accepted %s", x)
		}
	}
	r := []vmassResult{
		row("health", "vmass", "1", now.Unix()), row("age", "vmass", "3", now.Unix()),
		row("probeAge", "vmass", "181", now.Unix()), row("ssl", "vmass", "1", now.Unix()),
	}
	if got, err := parseVMASS(r, now); err != nil || got.Services != nil {
		t.Fatalf("stale service data = %+v, %v", got.Services, err)
	}
}
