//go:build windows

package overview

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

var (
	ErrVPSNoSSH             = errors.New("Windows OpenSSH client is unavailable")
	ErrVPSSSHHostKey        = errors.New("the VPS SSH host key is unknown or has changed")
	ErrVPSSSHKeyPermissions = errors.New("OpenSSH rejected the private key permissions")
	ErrVPSSSHAuth           = errors.New("SSH public-key authentication failed")
	ErrVPSSSHConnect        = errors.New("could not connect to the VPS with SSH")
	ErrVPSPrometheus        = errors.New("Prometheus is unavailable at the configured VPS address")
	ErrVPSMetrics           = errors.New("Prometheus did not return a fresh single-host sample")
)

func ReadVPS(ctx context.Context, settings VPSConnection) (VPSStats, error) {
	if !settings.Valid() {
		return VPSStats{}, ErrVPSSSHConnect
	}
	if settings.LocalPort != 0 {
		return ReadVMASSMount(ctx, settings.LocalPort, settings.Mount)
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return VPSStats{}, ErrVPSNoSSH
	}
	ssh := filepath.Join(system, "OpenSSH", "ssh.exe")
	if info, err := os.Stat(ssh); err != nil || info.IsDir() {
		return VPSStats{}, ErrVPSNoSSH
	}
	data, err := readVMASSOverSSH(ctx, ssh, settings)
	if err != nil {
		return data, err
	}
	if data.PingMS == nil {
		data.PingMS = readVPSLatency(ctx, ssh, settings)
		if data.PingMS != nil {
			data.PingSource = "ssh"
		}
	}
	if settings.Checks != (VPSChecks{}) {
		data.Services = mergeVPSServices(data.Services, readVPSChecks(ctx, ssh, settings))
	}
	return data, nil
}

func vpsSSHArgs(connection VPSConnection) []string {
	return append(vpsSSHOptions(connection), "-W", connection.PrometheusAddress(), "--", connection.SSHHost)
}

func vpsSSHOptions(connection VPSConnection) []string {
	args := []string{
		"-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
		"-o", "PreferredAuthentications=publickey", "-o", "PermitLocalCommand=no",
		"-o", "ForwardAgent=no", "-o", "ForwardX11=no",
		"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "ClearAllForwardings=yes",
		"-o", "ConnectionAttempts=1", "-o", "ConnectTimeout=6", "-o", "LogLevel=ERROR",
	}
	if connection.SSHPort != 0 {
		args = append(args, "-p", strconv.Itoa(int(connection.SSHPort)))
	}
	return args
}

// OpenSSH carries a single HTTP request on a private stdio channel. On Windows
// no persistent SSH process or listening TCP socket is needed.
func readVMASSOverSSH(ctx context.Context, ssh string, settings VPSConnection) (VPSStats, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := newVMASSRequest(ctx, settings.PrometheusAddress(), settings.Mount)
	if err != nil {
		return VPSStats{}, err
	}
	cmd := exec.CommandContext(ctx, ssh, vpsSSHArgs(settings)...)
	configureCommand(cmd)
	return runVPSExchange(req, cmd)
}

func runVPSExchange(req *http.Request, cmd *exec.Cmd) (VPSStats, error) {
	req.Close = true
	input, err := cmd.StdinPipe()
	if err != nil {
		return VPSStats{}, err
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return VPSStats{}, err
	}
	defer output.Close()
	diagnostic := cappedSSHOutput{limit: 8192}
	cmd.Stderr = &diagnostic
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return VPSStats{}, ErrVPSSSHConnect
	}
	// OpenSSH forwards stdin EOF to Prometheus. Keep stdin open until the
	// response is read, since Prometheus cancels queries when the peer closes.
	_ = req.Write(input)
	resp, _ := http.ReadResponse(bufio.NewReader(io.LimitReader(output, vmassMaxBody+(64<<10))), req)
	var data VPSStats
	var dataErr error
	if resp != nil && resp.StatusCode == http.StatusOK {
		data, dataErr = readVMASSResponse(resp)
	}
	input.Close()
	output.Close()
	waitErr := cmd.Wait()
	if req.Context().Err() != nil {
		return VPSStats{}, req.Context().Err()
	}
	if resp == nil && waitErr != nil {
		return VPSStats{}, classifyVPSFailure(diagnostic.body.String())
	}
	if resp == nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return VPSStats{}, ErrVPSPrometheus
	}
	if dataErr != nil {
		return VPSStats{}, ErrVPSMetrics
	}
	return data, nil
}

func classifyVPSFailure(message string) error {
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "host key verification failed"),
		strings.Contains(lower, "host identification has changed"):
		return ErrVPSSSHHostKey
	case strings.Contains(lower, "unprotected private key file"), strings.Contains(lower, "bad permissions"):
		return ErrVPSSSHKeyPermissions
	case strings.Contains(lower, "permission denied"),
		strings.Contains(lower, "authentication failed"):
		return ErrVPSSSHAuth
	case strings.Contains(lower, "stdio forwarding failed"),
		strings.Contains(lower, "open failed"),
		strings.Contains(lower, "administratively prohibited"):
		return ErrVPSPrometheus
	default:
		return ErrVPSSSHConnect
	}
}

type cappedSSHOutput struct {
	body     bytes.Buffer
	limit    int
	exceeded bool
}

func (b *cappedSSHOutput) Write(p []byte) (int, error) {
	remaining := b.limit - b.body.Len()
	b.exceeded = b.exceeded || len(p) > remaining
	b.body.Write(p[:min(len(p), remaining)])
	return len(p), nil
}
