package main

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lxn/walk"
	"syncvoice/internal/overview"
)

func TestOverviewSystemCard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &desktop{english: true}
	if err := d.createWindow(walk.IconApplication()); err != nil {
		t.Fatal(err)
	}
	defer disposeWindow(d.window)
	h := &d.dashboard.overview.host
	now := time.Now()
	h.current = overview.HostSnapshot{
		At: now, CPU: 37, CPUOK: true, CPUs: 12, MemoryUsed: 4 << 30, MemoryTotal: 16 << 30,
		Storage: []overview.HostDisk{{Name: "D:", Available: 32 << 30, Total: 64 << 30}},
		Network: overview.HostNetwork{Known: true, Active: 1, Ethernet: 1, RateOK: true, Down: 2048, Up: 1024},
		Uptime:  3 * time.Hour, Battery: &overview.HostBattery{Percent: 71, ACOK: true, OnAC: true},
	}
	d.renderOverviewHost(now)
	if h.cpuBar.Value() != 37 || h.ramBar.Value() != 25 || !strings.Contains(h.storage.Text(), "D: 32.0 GiB free") || !strings.Contains(h.network.Text(), "2.0 KiB/s") || !strings.Contains(h.power.Text(), "Battery 71%") {
		t.Fatalf("wrong card: %s\n%s\n%s\n%s\n%s", h.cpu.Text(), h.ram.Text(), h.storage.Text(), h.network.Text(), h.power.Text())
	}
	d.renderOverviewHost(now.Add(9 * time.Second))
	if !strings.Contains(h.cpu.Text(), "No reading yet") || strings.Contains(h.network.Text(), "KiB/s") {
		t.Fatal("old samples were still presented as current")
	}
}
