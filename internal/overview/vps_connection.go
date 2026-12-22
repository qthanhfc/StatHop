package overview

import (
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

const DefaultVPSPrometheusPort = 9090

type VPSConnection struct {
	SSHHost        string    `json:"sshHost,omitempty"`
	SSHPort        uint16    `json:"sshPort,omitempty"`
	PrometheusHost string    `json:"prometheusHost,omitempty"`
	PrometheusPort uint16    `json:"prometheusPort,omitempty"`
	LocalPort      uint16    `json:"localPort,omitempty"`
	Mount          string    `json:"mount,omitempty"`
	Checks         VPSChecks `json:"checks,omitzero"`
}

type VPSChecks struct {
	NginxContainer    string `json:"nginxContainer,omitempty"`
	PostgresContainer string `json:"postgresContainer,omitempty"`
	RedisContainer    string `json:"redisContainer,omitempty"`
	TLSHost           string `json:"tlsHost,omitempty"`
}

func (c VPSChecks) Valid() bool {
	for _, name := range []string{c.NginxContainer, c.PostgresContainer, c.RedisContainer, c.TLSHost} {
		if name != "" && (len(name) > 253 || !sshHostPattern.MatchString(name)) {
			return false
		}
	}
	return true
}

var sshHostPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
var sshUserPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func ParseVPSSSHHost(raw string) (string, error) {
	target := strings.TrimSpace(raw)
	user, host, hasUser := strings.Cut(target, "@")
	if !hasUser {
		host = user
	}
	if len(target) > 254 || (hasUser && !sshUserPattern.MatchString(user)) || !validVPSHost(host) {
		return "", errors.New("expected user@host or an SSH host alias")
	}
	return target, nil
}

func ParseVPSPrometheusHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host != "" && (len(host) > 253 || !validVPSHost(host)) {
		return "", errors.New("expected a Prometheus hostname or IP address")
	}
	return host, nil
}

func validVPSHost(host string) bool {
	address, err := netip.ParseAddr(host)
	return (err == nil && address.Zone() == "") || sshHostPattern.MatchString(host)
}

func ParseVPSPort(raw string) (uint16, error) {
	port, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 16)
	if err != nil || port == 0 {
		return 0, errors.New("expected a port between 1 and 65535")
	}
	return uint16(port), nil
}

func (v VPSConnection) Valid() bool {
	if _, err := ParseVPSMount(v.Mount); err != nil {
		return false
	}
	if v.LocalPort != 0 {
		return v.LocalPort >= 1024 && v.SSHHost == "" && v.SSHPort == 0 && v.PrometheusHost == "" && v.PrometheusPort == 0 && v.Checks == (VPSChecks{})
	}
	prometheus, err := ParseVPSPrometheusHost(v.PrometheusHost)
	if err != nil || prometheus != v.PrometheusHost {
		return false
	}
	host, err := ParseVPSSSHHost(v.SSHHost)
	return err == nil && host == v.SSHHost && v.Checks.Valid()
}

func (v VPSConnection) PrometheusAddress() string {
	host, port := v.PrometheusHost, v.PrometheusPort
	if host == "" {
		host = "127.0.0.1"
	}
	if port == 0 {
		port = DefaultVPSPrometheusPort
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}
