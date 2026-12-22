package main

import (
	"os"
	"path/filepath"
	"testing"

	"syncvoice/internal/overview"
)

func TestOverviewVPSRemembersConnectionAndDisconnect(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "vmass-vps.json")
	if err := os.WriteFile(filepath.Join(dir, "vmass-vps-port.txt"), []byte("19090\r\n/data"), 0600); err != nil {
		t.Fatal(err)
	}
	legacy := readOverviewVPSSettings(file)
	if !legacy.Enabled || legacy.Connection.LocalPort != 19090 || legacy.Connection.Mount != "/data" {
		t.Fatalf("legacy VPS settings = %+v", legacy)
	}
	want := overviewVPSSettings{Enabled: true, Connection: overview.VPSConnection{
		SSHHost: "ops@vps.example.com", SSHPort: 2222, PrometheusHost: "172.18.0.3", PrometheusPort: 19091, Mount: "/",
	}}
	if err := writeOverviewVPSSettings(file, want); err != nil {
		t.Fatal(err)
	}
	if got := readOverviewVPSSettings(file); got != want {
		t.Fatalf("new settings = %+v, want %+v", got, want)
	}
	want.Enabled = false
	if err := writeOverviewVPSSettings(file, want); err != nil {
		t.Fatal(err)
	}
	if got := readOverviewVPSSettings(file); got != want {
		t.Fatalf("disconnected settings = %+v, want %+v", got, want)
	}
}
