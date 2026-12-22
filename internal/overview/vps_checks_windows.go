//go:build windows

package overview

import (
	"context"
	_ "embed"
	"encoding/json"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

//go:embed vps_checks.py
var vpsChecksScript string

func readVPSChecks(ctx context.Context, ssh string, settings VPSConnection) *VPSServices {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	checks := settings.Checks
	args := append(vpsSSHOptions(settings), "--", settings.SSHHost, "python3", "-")
	for _, name := range []string{checks.NginxContainer, checks.PostgresContainer, checks.RedisContainer, checks.TLSHost} {
		if name == "" {
			name = "-"
		}
		args = append(args, name)
	}
	cmd := exec.CommandContext(ctx, ssh, args...)
	configureCommand(cmd)
	cmd.Stdin = strings.NewReader(vpsChecksScript)
	var reply = cappedSSHOutput{limit: 4096}
	cmd.Stdout = &reply
	cmd.WaitDelay = time.Second
	var services VPSServices
	if cmd.Run() != nil || reply.exceeded || json.Unmarshal(reply.body.Bytes(), &services) != nil || services == (VPSServices{}) {
		return nil
	}
	return &services
}

func mergeVPSServices(primary, extra *VPSServices) *VPSServices {
	if primary == nil {
		return extra
	}
	if extra == nil {
		return primary
	}
	merged := *primary
	for _, field := range []struct {
		current **float64
		new     *float64
	}{
		{&merged.Nginx, extra.Nginx}, {&merged.Docker, extra.Docker}, {&merged.Containers, extra.Containers},
		{&merged.Postgres, extra.Postgres}, {&merged.Redis, extra.Redis}, {&merged.RedisPercent, extra.RedisPercent},
		{&merged.RedisMemory, extra.RedisMemory},
		{&merged.SSL, extra.SSL}, {&merged.SSLExpiry, extra.SSLExpiry},
	} {
		if *field.current == nil {
			*field.current = field.new
		}
	}
	return &merged
}

func readVPSLatency(ctx context.Context, ssh string, settings VPSConnection) *float64 {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ssh, append(vpsSSHOptions(settings), "-G", "--", settings.SSHHost)...)
	configureCommand(cmd)
	var config = cappedSSHOutput{limit: 32 << 10}
	cmd.Stdout = &config
	cmd.WaitDelay = time.Second
	if cmd.Run() != nil || config.exceeded {
		return nil
	}
	address := vpsSSHDialAddress(config.body.String())
	if address == "" {
		return nil
	}
	started := time.Now()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil
	}
	ms := float64(time.Since(started)) / float64(time.Millisecond)
	conn.Close()
	return &ms
}

func vpsSSHDialAddress(config string) string {
	var host string
	var port uint16
	for _, line := range strings.Split(config, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch key {
		case "hostname":
			host = value
		case "port":
			port, _ = ParseVPSPort(value)
		case "proxyjump", "proxycommand":
			if value != "none" && value != "" {
				return ""
			}
		}
	}
	if !validVPSHost(host) || port == 0 {
		return ""
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}
