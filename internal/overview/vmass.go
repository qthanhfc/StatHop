package overview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const vmassJob = `{job="node-exporter"}`
const vmassMaxBody = 256 << 10
const vmassClockQuery = `label_replace(vector(time()), "sv_metric", "serverTime", "sv_metric", "^$")`
const vmassCPUQuery = `100 * (1 - avg by(instance)(rate(node_cpu_seconds_total{job="node-exporter",mode="idle"}[2m]%s)))`
const vmassCPUSamples = 18

var vmassQueries = [][2]string{
	{"health", `up` + vmassJob},
	{"age", `time() - timestamp(node_boot_time_seconds` + vmassJob + `)`},
	{"cpu", fmt.Sprintf(vmassCPUQuery, "")},
	{"cpuSampleTime", `min by(instance)(timestamp(node_cpu_seconds_total{job="node-exporter",mode="idle"}))`},
	{"memoryTotal", `node_memory_MemTotal_bytes` + vmassJob},
	{"memoryAvailable", `node_memory_MemAvailable_bytes` + vmassJob},
	{"uptime", `time() - node_boot_time_seconds` + vmassJob},
	{"down", `sum by(instance)(rate(node_network_receive_bytes_total{job="node-exporter",device!~"lo|veth.*|docker.*|br-.*|cni.*|flannel.*"}[2m]))`},
	{"upBytes", `sum by(instance)(rate(node_network_transmit_bytes_total{job="node-exporter",device!~"lo|veth.*|docker.*|br-.*|cni.*|flannel.*"}[2m]))`},
	{"vcpus", `count by(instance)(node_cpu_seconds_total{job="node-exporter",mode="idle"})`},
	{"load1", `node_load1` + vmassJob},
	{"load5", `node_load5` + vmassJob},
	{"load15", `node_load15` + vmassJob},
	{"host", `node_uname_info` + vmassJob},
	{"os", `node_os_info` + vmassJob},
	{"probeAge", `time() - ` + vmassProbe("probe_timestamp_seconds")},
	{"ping", vmassProbe("ping_seconds")},
	{"nginx", vmassProbe("nginx_up")},
	{"docker", vmassProbe("docker_up")},
	{"containers", vmassProbe("docker_running_containers")},
	{"postgres", vmassProbe("postgres_up")},
	{"redis", vmassProbe("redis_up")},
	{"redisPercent", vmassProbe("redis_memory_percent")},
	{"ssl", vmassProbe("ssl_valid")},
	{"sslExpiry", vmassProbe("ssl_expiry_timestamp_seconds")},
}

// vmassProbe reads a metric of the probe on a server. Probes set up before the
// app had its name still write syncvoice_.
func vmassProbe(metric string) string {
	return "(stathop_vps_" + metric + vmassJob + " or syncvoice_vps_" + metric + vmassJob + ")"
}

var vmassHTTP = &http.Client{
	Timeout: 6 * time.Second,
	Transport: &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		MaxIdleConns:          2,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 4 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type VPSStats struct {
	CPUSampleAt   time.Time    `json:"-"`
	CPUSampleID   int64        `json:"-"`
	CPU           *float64     `json:"cpu,omitempty"`
	CPUHistory    []float64    `json:"cpuHistory,omitempty"`
	Down          *float64     `json:"down,omitempty"`
	Up            *float64     `json:"up,omitempty"`
	UptimeSeconds *float64     `json:"uptimeSeconds,omitempty"`
	MemoryUsed    uint64       `json:"memoryUsed,omitempty"`
	MemoryTotal   uint64       `json:"memoryTotal,omitempty"`
	Updated       time.Time    `json:"updated,omitzero"`
	Name          string       `json:"name,omitempty"`
	OS            string       `json:"os,omitempty"`
	VCPUs         *float64     `json:"vcpus,omitempty"`
	Load          [3]*float64  `json:"load"`
	Disk          *PhoneSpace  `json:"disk,omitempty"`
	PingMS        *float64     `json:"pingMS,omitempty"`
	PingSource    string       `json:"pingSource,omitempty"`
	Services      *VPSServices `json:"services,omitempty"`
}

type VPSServices struct {
	SampleAt     time.Time `json:"-"`
	SampleID     int64     `json:"-"`
	Nginx        *float64  `json:"nginx,omitempty"`
	Docker       *float64  `json:"docker,omitempty"`
	Containers   *float64  `json:"containers,omitempty"`
	Postgres     *float64  `json:"postgres,omitempty"`
	Redis        *float64  `json:"redis,omitempty"`
	RedisPercent *float64  `json:"redisPercent,omitempty"`
	RedisMemory  *float64  `json:"redisMemory,omitempty"`
	SSL          *float64  `json:"ssl,omitempty"`
	SSLExpiry    *float64  `json:"sslExpiry,omitempty"`
}
type vmassResult struct {
	Metric map[string]string
	Value  []json.RawMessage
}
type vmassResponse struct {
	Status string
	Data   struct {
		ResultType string
		Result     []vmassResult
	}
}

func ParseVPSTunnelPort(raw string) (uint16, error) {
	p, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 16)
	if err != nil || p < 1024 {
		return 0, errors.New("expected a local port between 1024 and 65535")
	}
	return uint16(p), nil
}

func ParseVPSMount(raw string) (string, error) {
	mount := strings.TrimSpace(raw)
	if mount != "" && (!path.IsAbs(mount) || path.Clean(mount) != mount || len(mount) > 160 ||
		strings.ContainsAny(mount, "\\\r\n\x00")) {
		return "", errors.New("expected an absolute VPS mount path")
	}
	return mount, nil
}

// ReadVMASS makes only a fixed, read-only Prometheus query through an
// already-authorized local tunnel. It never opens a tunnel or scans ports.
func ReadVMASS(ctx context.Context, port uint16) (VPSStats, error) {
	return ReadVMASSMount(ctx, port, "")
}

func ReadVMASSMount(ctx context.Context, port uint16, mount string) (VPSStats, error) {
	if port < 1024 {
		return VPSStats{}, errors.New("VMASS tunnel is not configured")
	}
	req, err := newVMASSRequest(ctx, fmt.Sprintf("127.0.0.1:%d", port), mount)
	if err != nil {
		return VPSStats{}, err
	}
	resp, err := vmassHTTP.Do(req)
	if err != nil {
		return VPSStats{}, err
	}
	return readVMASSResponse(resp)
}

func newVMASSRequest(ctx context.Context, address, mount string) (*http.Request, error) {
	mount, err := ParseVPSMount(mount)
	if err != nil {
		return nil, err
	}
	if mount == "" {
		mount = "/"
	}
	filter := `{job="node-exporter",fstype!~"overlay|tmpfs|rootfs",mountpoint=` + strconv.Quote(mount) + `}`
	sources := append(append([][2]string(nil), vmassQueries...),
		[2]string{"diskTotal", "node_filesystem_size_bytes" + filter},
		[2]string{"diskFree", "node_filesystem_free_bytes" + filter})
	queries := make([]string, 0, len(sources)+vmassCPUSamples)
	queries = append(queries, vmassClockQuery)
	for _, p := range sources {
		queries = append(queries, fmt.Sprintf(`label_replace((%s), "sv_metric", "%s", "instance", ".+")`, p[1], p[0]))
	}
	for minutes := 1; minutes < vmassCPUSamples; minutes++ {
		expr := fmt.Sprintf(vmassCPUQuery, fmt.Sprintf(" offset %dm", minutes))
		queries = append(queries, fmt.Sprintf(`label_replace((%s), "sv_metric", "cpu-%d", "instance", ".+")`, expr, minutes))
	}
	u := url.URL{Scheme: "http", Host: address, Path: "/api/v1/query"}
	form := url.Values{"query": {strings.Join(queries, " or ")}, "timeout": {"4s"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

func readVMASSResponse(resp *http.Response) (VPSStats, error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return VPSStats{}, errors.New("Prometheus request not available")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, vmassMaxBody+1))
	if err != nil || len(b) > vmassMaxBody {
		return VPSStats{}, errors.New("unexpected Prometheus response size")
	}
	var reply vmassResponse
	if json.Unmarshal(b, &reply) != nil || reply.Status != "success" || reply.Data.ResultType != "vector" {
		return VPSStats{}, errors.New("invalid Prometheus response")
	}
	return parseVMASS(reply.Data.Result, time.Now())
}

func parseVMASS(rows []vmassResult, now time.Time) (VPSStats, error) {
	var out VPSStats
	// Prometheus timestamps are relative to its query clock. The boot sample
	// age also comes from Prometheus. Use the PC clock only for display.
	reference := float64(now.Unix())
	haveReference := false
	for _, row := range rows {
		if row.Metric["sv_metric"] != "serverTime" || row.Metric["instance"] != "" {
			continue
		}
		ts, value, ok := rawVMASSValue(row)
		if !ok || value <= 0 || math.Abs(ts-value) > 1 || haveReference {
			return out, errors.New("invalid Prometheus query clock")
		}
		reference, haveReference = value, true
	}
	good := map[string]bool{}
	for _, row := range rows {
		if row.Metric["sv_metric"] == "health" && row.Metric["instance"] != "" {
			if value, ok := vmassValue(row, reference); ok && value == 1 {
				good[row.Metric["instance"]] = true
			}
		}
	}
	if len(good) != 1 {
		return out, errors.New("VMASS needs exactly one healthy node-exporter target")
	}
	values := map[string]float64{}
	labels := map[string]map[string]string{}
	for _, row := range rows {
		if !good[row.Metric["instance"]] {
			continue
		}
		key := row.Metric["sv_metric"]
		if v, ok := vmassValue(row, reference); ok && key != "" {
			if _, exists := values[key]; exists {
				return out, errors.New("ambiguous VMASS metric")
			}
			values[key] = v
			labels[key] = row.Metric
		}
	}
	if age, ok := values["age"]; !ok || age < 0 || age > 90 {
		return out, errors.New("no fresh VMASS host sample")
	}
	value := func(k string, max float64) *float64 {
		v, ok := values[k]
		if !ok || v < 0 || v > max {
			return nil
		}
		return &v
	}
	out.CPU = value("cpu", 100)
	if out.CPU != nil {
		// The instant-query timestamp is not the exporter sample timestamp.
		if seconds, ok := values["cpuSampleTime"]; ok && seconds > 0 {
			age := reference - seconds
			if age >= 0 && age <= 90 {
				out.CPUSampleAt = now.Add(-time.Duration(age * float64(time.Second)))
				out.CPUSampleID = int64(math.Round(seconds * 1000))
			}
		}
		out.CPUHistory = append(out.CPUHistory, *out.CPU)
		for minutes := 1; minutes < vmassCPUSamples; minutes++ {
			point := value("cpu-"+strconv.Itoa(minutes), 100)
			if point == nil {
				break
			}
			out.CPUHistory = append(out.CPUHistory, *point)
		}
		slices.Reverse(out.CPUHistory)
	}
	out.Name = labels["host"]["nodename"]
	out.OS = labels["os"]["pretty_name"]
	out.VCPUs = value("vcpus", 8192)
	out.Load = [3]*float64{value("load1", 1e6), value("load5", 1e6), value("load15", 1e6)}
	out.Down, out.Up = value("down", 1e13), value("upBytes", 1e13)
	out.UptimeSeconds = value("uptime", 1e10)
	if total, available := value("memoryTotal", 1e16), value("memoryAvailable", 1e16); total != nil && available != nil && *total > 0 && *available <= *total {
		out.MemoryTotal = uint64(*total)
		out.MemoryUsed = uint64(*total - *available)
	}
	if total, free := value("diskTotal", 1e16), value("diskFree", 1e16); total != nil && free != nil && *total > 0 && *free <= *total {
		out.Disk = &PhoneSpace{Used: uint64(*total - *free), Total: uint64(*total)}
	}
	if age, ok := values["probeAge"]; ok && age >= -30 && age <= 180 {
		if ping := value("ping", 60); ping != nil {
			ms := *ping * 1000
			out.PingMS = &ms
		}
		status := func(k string) *float64 {
			p, ok := values[k]
			if !ok || (p != 0 && p != 1) {
				return nil
			}
			return &p
		}
		out.Services = &VPSServices{
			Nginx: status("nginx"), Docker: status("docker"), Containers: value("containers", 1e5),
			Postgres: status("postgres"), Redis: status("redis"), RedisPercent: value("redisPercent", 1e4),
			SSL: status("ssl"), SSLExpiry: value("sslExpiry", 1e10),
		}
		if age >= 0 && haveReference {
			out.Services.SampleAt = now.Add(-time.Duration(age * float64(time.Second)))
			out.Services.SampleID = int64(math.Round((reference - age) * 1000))
		}
	}
	out.Updated = now
	return out, nil
}

func vmassValue(row vmassResult, reference float64) (float64, bool) {
	ts, value, ok := rawVMASSValue(row)
	age := reference - ts
	return value, ok && age >= -30 && age <= 90
}

func rawVMASSValue(row vmassResult) (float64, float64, bool) {
	if len(row.Value) != 2 {
		return 0, 0, false
	}
	var ts float64
	var val string
	if json.Unmarshal(row.Value[0], &ts) != nil || json.Unmarshal(row.Value[1], &val) != nil {
		return 0, 0, false
	}
	f, e := strconv.ParseFloat(val, 64)
	return ts, f, e == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}
