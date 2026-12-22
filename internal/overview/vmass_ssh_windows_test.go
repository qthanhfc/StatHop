//go:build windows

package overview

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVPSQuickConnectAddress(t *testing.T) {
	for _, addr := range []string{"vmass", "ops@vps.example.com", "ops@192.0.2.1", "ops@2001:db8::12"} {
		c := VPSConnection{SSHHost: addr}
		if !c.Valid() {
			t.Errorf("rejected %q", addr)
			continue
		}
		args := vpsSSHArgs(c)
		if !slices.Equal(args[len(args)-4:], []string{"-W", "127.0.0.1:9090", "--", addr}) ||
			!slices.Contains(args, "StrictHostKeyChecking=yes") || !slices.Contains(args, "BatchMode=yes") {
			t.Errorf("SSH arguments = %q", args)
		}
	}
	for _, addr := range []string{"-Fconfig", "user@-host", "user@host -oFoo=bar", "ssh://host", "host:2200", "user@a@b"} {
		if (VPSConnection{SSHHost: addr}).Valid() {
			t.Errorf("accepted %q as an SSH host", addr)
		}
	}
	c := VPSConnection{SSHHost: "vmass", SSHPort: 2222, PrometheusPort: 19090}
	args := vpsSSHArgs(c)
	if !slices.Equal(args[len(args)-6:], []string{"-p", "2222", "-W", "127.0.0.1:19090", "--", "vmass"}) {
		t.Errorf("custom SSH arguments = %q", args)
	}
}

func TestVPSLatencyUsesEffectiveDirectEndpoint(t *testing.T) {
	if got := vpsSSHDialAddress("hostname fd00::42\nport 2222\nproxycommand none\n"); got != "[fd00::42]:2222" {
		t.Fatalf("dial destination = %q", got)
	}
	if got := vpsSSHDialAddress("hostname vmass.example.test\nport 22\nproxyjump bastion\n"); got != "" {
		t.Fatalf("unexpected direct dial for proxied SSH: %q", got)
	}
}

func TestVPSQuickConnectRestoresPrometheusDestination(t *testing.T) {
	for _, tc := range []struct{ host, destination string }{
		{"172.18.0.3", "172.18.0.3:9090"},
		{"prometheus.example.internal", "prometheus.example.internal:9090"},
		{"fd00::3", "[fd00::3]:9090"},
		{"", "127.0.0.1:9090"},
		{"user@prometheus", ""},
		{"http://prometheus", ""},
		{"prometheus:9090", ""},
	} {
		t.Run(tc.host, func(t *testing.T) {
			var c VPSConnection
			if err := json.Unmarshal([]byte(fmt.Sprintf(`{"sshHost":"vmass","prometheusHost":%q}`, tc.host)), &c); err != nil {
				t.Fatal(err)
			}
			if tc.destination == "" {
				if c.Valid() {
					t.Fatal("invalid Prometheus host was accepted")
				}
				return
			}
			if !c.Valid() {
				t.Fatal("saved VPS connection was rejected")
			}
			args := vpsSSHArgs(c)
			if !slices.Equal(args[len(args)-4:], []string{"-W", tc.destination, "--", "vmass"}) {
				t.Fatalf("saved destination was not restored: %q", args)
			}
		})
	}
}

func TestVPSQuickConnectExchange(t *testing.T) {
	for _, entry := range []struct {
		scenario string
		want     error
	}{{"ok", nil}, {"keep-input-open", nil}, {"host-key", ErrVPSSSHHostKey}, {"key-permissions", ErrVPSSSHKeyPermissions}, {"auth", ErrVPSSSHAuth},
		{"forward", ErrVPSPrometheus}, {"redirect", ErrVPSPrometheus}} {
		t.Run(entry.scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			req, err := newVMASSRequest(ctx, "127.0.0.1:19090", "/data")
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestVPSQuickConnectFixture$")
			cmd.Env = append(os.Environ(), "SYNCVOICE_TEST_VPS_EXCHANGE="+entry.scenario)
			got, err := runVPSExchange(req, cmd)
			if !errors.Is(err, entry.want) {
				t.Fatalf("read error = %v, want %v", err, entry.want)
			}
			if entry.want == nil && (got.CPU == nil || *got.CPU != 42) {
				t.Fatalf("read = %+v", got)
			}
		})
	}
}

func TestVPSQuickConnectFixture(t *testing.T) {
	scenario := os.Getenv("SYNCVOICE_TEST_VPS_EXCHANGE")
	if scenario == "" {
		return
	}
	input := bufio.NewReader(os.Stdin)
	req, err := http.ReadRequest(input)
	if err != nil || req.Method != "POST" || req.Host != "127.0.0.1:19090" || !req.Close ||
		req.URL.Path != "/api/v1/query" || !strings.Contains(req.FormValue("query"), `mountpoint="/data"`) {
		os.Exit(2)
	}
	switch scenario {
	case "keep-input-open":
		closed := make(chan struct{})
		go func() {
			_, _ = input.ReadByte()
			close(closed)
		}()
		select {
		case <-closed:
			fmt.Fprint(os.Stdout, "HTTP/1.1 499 Client Closed Request\r\nContent-Length: 0\r\n\r\n")
			os.Exit(0)
		case <-time.After(100 * time.Millisecond):
		}
	case "host-key":
		fmt.Fprintln(os.Stderr, "Host key verification failed.")
		os.Exit(255)
	case "key-permissions":
		fmt.Fprintln(os.Stderr, "UNPROTECTED PRIVATE KEY FILE!\nPermission denied (publickey).")
		os.Exit(255)
	case "auth":
		fmt.Fprintln(os.Stderr, "Permission denied (publickey).")
		os.Exit(255)
	case "forward":
		fmt.Fprintln(os.Stderr, "channel 0: open failed: administratively prohibited")
		os.Exit(255)
	case "redirect":
		fmt.Fprint(os.Stdout, "HTTP/1.1 302 Found\r\nLocation: https://example.invalid/\r\nContent-Length: 0\r\n\r\n")
		os.Exit(0)
	}
	var response vmassResponse
	response.Status = "success"
	response.Data.ResultType = "vector"
	for key, val := range map[string]string{"health": "1", "age": "3", "cpu": "42"} {
		response.Data.Result = append(response.Data.Result, vmassResult{
			Metric: map[string]string{"sv_metric": key, "instance": "fixture"},
			Value:  []json.RawMessage{json.RawMessage(fmt.Sprint(time.Now().Unix())), json.RawMessage(fmt.Sprintf("%q", val))},
		})
	}
	b, err := json.Marshal(response)
	if err != nil {
		os.Exit(2)
	}
	fmt.Fprintf(os.Stdout, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(b), b)
	os.Exit(0)
}
