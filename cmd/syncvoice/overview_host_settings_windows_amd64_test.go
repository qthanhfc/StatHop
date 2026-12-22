package main

import (
	"os"
	"path/filepath"
	"testing"

	"syncvoice/internal/overview"
)

func TestOverviewHostSettingsSurviveRestartAndHardwareRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overview-host.json")
	settings := readOverviewHostSettings(path)
	if settings != (overviewHostSettings{Disk: "C:", Adapter: "auto", SampleSeconds: 2}) {
		t.Fatalf("defaults = %+v", settings)
	}
	const adapter = "{4BE7A02E-22C4-49A6-A40B-75EFACDD0468}"
	host := overview.HostSnapshot{Storage: []overview.HostDisk{{Name: "D:"}}, Network: overview.HostNetwork{
		Adapters: []overview.HostAdapter{{ID: adapter, Name: "Ethernet"}},
	}}
	if !settings.edit(host, "disk", "D:") || !settings.edit(host, "adapter", adapter) || !settings.edit(host, "sampleSeconds", "10") {
		t.Fatal("could not set valid PC options")
	}
	if settings.edit(host, "disk", "Z:") || settings.edit(host, "adapter", "missing") || settings.edit(host, "sampleSeconds", "3") {
		t.Fatal("accepted an option outside the available choices")
	}
	if err := writeOverviewJSON(path, settings); err != nil {
		t.Fatal(err)
	}
	d := new(desktop)
	d.dashboard.overview.host.settings = readOverviewHostSettings(path)
	state := d.sourcePCState()
	if state.Settings != settings || !state.Disks[0].Disabled || state.Disks[0].Code != "D:" ||
		!state.Adapters[1].Disabled || state.Adapters[1].Code != adapter {
		t.Fatalf("hardware missing at startup should keep the saved preferences: %+v", state)
	}
	if !settings.edit(host, "disk", "all") || !settings.edit(host, "adapter", "auto") || !settings.edit(host, "sampleSeconds", "5") {
		t.Fatal("could not change the saved options")
	}
	if err := writeOverviewJSON(path, settings); err != nil {
		t.Fatal(err)
	}
	if got := readOverviewHostSettings(path); got != settings {
		t.Fatalf("replaced settings = %+v; expected %+v", got, settings)
	}
	if err := os.WriteFile(path, []byte(`{"disk":"d:","adapter":"bad","sampleSeconds":3}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readOverviewHostSettings(path); got != (overviewHostSettings{Disk: "D:", Adapter: "auto", SampleSeconds: 2}) {
		t.Fatalf("invalid fields should use defaults without losing a valid disk: %+v", got)
	}
}
