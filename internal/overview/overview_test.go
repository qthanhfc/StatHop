package overview

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRPCSkipsUnsolicitedMessages(t *testing.T) {
	var request bytes.Buffer
	scan := bufio.NewScanner(strings.NewReader("{\"method\":\"account/rateLimits/updated\"}\n{\"id\":2,\"result\":{\"usedPercent\":0}}\n"))
	var result Limit
	if err := rpc(&request, scan, 2, "account/rateLimits/read", nil, &result); err != nil || result.Used == nil || *result.Used != 0 {
		t.Fatalf("unexpected result: %+v; %v", result, err)
	}
	if !strings.Contains(request.String(), "\"method\":\"account/rateLimits/read\"") {
		t.Fatal(request.String())
	}
}

func TestEmptyLimitIsNotZero(t *testing.T) {
	var result Limit
	if rpc(io.Discard, bufio.NewScanner(strings.NewReader("{\"id\":2,\"result\":{}}\n")), 2, "account/rateLimits/read", nil, &result) != nil || result.Used != nil {
		t.Fatal("absent usage became zero")
	}
}

func TestClaudeLoopbackAccumulatesCumulativeDeltas(t *testing.T) {
	c, err := NewClaudeCollector()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	client := &http.Client{Timeout: 2 * time.Second}
	send := func(timestamp, value string) {
		data := `{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"claude_code.token.usage","sum":{"aggregationTemporality":2,"dataPoints":[{"attributes":[{"key":"type","value":{"stringValue":"input"}}],"startTimeUnixNano":"1","timeUnixNano":"` + timestamp + `","asInt":"` + value + `"}]}}]}]}]}`
		r, e := client.Post(c.URL, "application/json", strings.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatal(r.Status)
		}
	}
	send("10", "5")
	send("20", "8")
	send("20", "8")
	send("15", "6")
	if got := c.Stats(); got.Input != 8 || got.Output != 0 || got.Updated.IsZero() {
		t.Fatalf("unexpected stats: %+v", got)
	}
	req, _ := http.NewRequest("POST", c.URL, strings.NewReader("{}"))
	req.Header.Set("Origin", "https://example.com")
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatal(res.Status)
	}
}
