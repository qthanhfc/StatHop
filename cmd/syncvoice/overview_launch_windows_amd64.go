package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const claudeOverviewInterval = "15000"

func overviewClaudeEnv(parent []string, endpoint string) ([]string, error) {
	// This launcher is for a new opted-in session only. Never replace an
	// existing environment-based exporter, destination or organizational choice.
	for _, env := range parent {
		k, _, _ := strings.Cut(env, "=")
		k = strings.ToUpper(k)
		if strings.HasPrefix(k, "OTEL_") || k == "CLAUDE_CODE_ENABLE_TELEMETRY" {
			return nil, errors.New("existing Claude telemetry configuration")
		}
	}
	env := append([]string{}, parent...)
	env = append(env,
		"CLAUDE_CODE_ENABLE_TELEMETRY=1",
		"OTEL_METRICS_EXPORTER=otlp",
		"OTEL_LOGS_EXPORTER=none",
		"OTEL_TRACES_EXPORTER=none",
		"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL=http/json",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT="+endpoint,
		"OTEL_METRIC_EXPORT_INTERVAL="+claudeOverviewInterval,
	)
	sort.Slice(env, func(i, j int) bool { return strings.ToUpper(env[i]) < strings.ToUpper(env[j]) })
	return env, nil
}

func launchOverviewClaude(endpoint, dir string) error {
	path, err := exec.LookPath("claude.exe")
	if err != nil {
		return err
	}
	env, err := overviewClaudeEnv(os.Environ(), endpoint)
	if err != nil {
		return err
	}
	var block []uint16
	for _, value := range env {
		encoded, e := windows.UTF16FromString(value)
		if e != nil {
			return e
		}
		block = append(block, encoded...)
	}
	block = append(block, 0)
	exe, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Create a console with genuine interactive standard handles, without
	// redirecting input/output to the SyncVoice process or running a shell.
	cmd, err := windows.UTF16PtrFromString("\"" + path + "\"")
	if err != nil {
		return err
	}
	cwd, err := windows.UTF16PtrFromString(filepath.Clean(dir))
	if err != nil {
		return err
	}
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err = windows.CreateProcess(exe, cmd, nil, nil, false, windows.CREATE_NEW_CONSOLE|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], cwd, &si, &pi); err != nil {
		return err
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return nil
}
