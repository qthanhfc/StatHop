package overview

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalPhoneSensorsSelectPackageAndFanFromFreshSnapshot(t *testing.T) {
	now := time.Now().UTC()
	path := filepath.Join(t.TempDir(), "hardware-sensors.json")
	data := fmt.Sprintf(`{"updated":%q,"sensors":[
		{"Name":"CPU Package","SensorType":"Temperature","Parent":"/intelcpu/0","Value":53},
		{"Name":"CPU Package","SensorType":"Temperature","Parent":"/intelcpu/1","Value":50},
		{"Name":"Temperature #2","SensorType":"Temperature","Parent":"/lpc/nct6779d/0","Value":121},
		{"Name":"Fan #1","SensorType":"Fan","Parent":"/lpc/nct6779d/0","Value":658},
		{"Name":"Fan #2","SensorType":"Fan","Parent":"/lpc/nct6779d/0","Value":745},
		{"Name":"Fan #3","SensorType":"Fan","Parent":"/lpc/nct6779d/0","Value":0}
	]}`, now.Format(time.RFC3339Nano))
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	sensors := readLocalPhoneSensors(path, now)
	if sensors.Temperature == nil || *sensors.Temperature != 53 || sensors.TemperatureSource != "cpu" {
		t.Fatalf("wrong CPU temperature selected: %+v", sensors)
	}
	if sensors.FanRPM == nil || *sensors.FanRPM != 745 || sensors.FanSource != "board" {
		t.Fatalf("wrong fan reading selected: %+v", sensors)
	}
	sensors = readLocalPhoneSensors(path, now.Add(30*time.Second))
	if sensors.FanRPM != nil || sensors.Temperature != nil {
		t.Fatalf("stale sensor readings remained visible: %+v", sensors)
	}
}

func TestInstalledPhoneSensorReaderRestoresRPMAfterRestart(t *testing.T) {
	now := time.Now().UTC()
	userConfig, programFiles := t.TempDir(), t.TempDir()
	write := func(dir string, at time.Time, rpm int) {
		t.Helper()
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		data := fmt.Sprintf(`{"updated":%q,"sensors":[{"Name":"Fan #1","SensorType":"Fan","Parent":"/lpc/nct6779d/0","Value":%d}]}`, at.Format(time.RFC3339Nano), rpm)
		if err := os.WriteFile(filepath.Join(dir, "hardware-sensors.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(userConfig, "StatHop"), now.Add(-time.Hour), 400)
	sensors := applyPhoneSensorSnapshots(PhoneSensors{}, userConfig, programFiles, now)
	if sensors.FanRPM != nil {
		t.Fatal("stale RPM should not be shown")
	}
	write(filepath.Join(programFiles, "StatHop Hardware Monitor"), now, 780)
	sensors = applyPhoneSensorSnapshots(PhoneSensors{}, userConfig, programFiles, now)
	if sensors.FanRPM == nil || *sensors.FanRPM != 780 || sensors.FanSource != "board" || sensors.FanReader != "hardware-monitor" {
		t.Fatalf("expected a fresh motherboard fan reading: %+v", sensors)
	}
	// A reader installed before the app had its name still works.
	programFiles = t.TempDir()
	write(filepath.Join(programFiles, "SyncVoice Hardware Monitor"), now, 910)
	sensors = applyPhoneSensorSnapshots(PhoneSensors{}, userConfig, programFiles, now)
	if sensors.FanRPM == nil || *sensors.FanRPM != 910 || sensors.FanReader != "hardware-monitor" {
		t.Fatalf("expected the reading of the old reader: %+v", sensors)
	}
}

func TestPhoneHostUsesChosenDriveAndAdapter(t *testing.T) {
	x := HostSnapshot{At: time.Now(), Storage: []HostDisk{
		{Name: "C:", Total: 250, Available: 50},
		{Name: "D:", Total: 500, Available: 450},
	}, Network: HostNetwork{RateOK: true, Down: 150, Up: 200, Adapters: []HostAdapter{
		{ID: "ethernet", Active: true, RateOK: true, Down: 0, Up: 20},
		{ID: "wifi"},
	}}}
	read := func(drive, adapter string) PhoneHost {
		return x.PhoneHost("PC", "Win 11", PhoneSensors{}, drive, adapter)
	}
	defaultHost := read("C:", "auto")
	if defaultHost.DiskName != "" || defaultHost.Disk == nil || *defaultHost.Disk != (PhoneSpace{Used: 200, Total: 250}) ||
		defaultHost.Down == nil || *defaultHost.Down != 150 || defaultHost.Up == nil || *defaultHost.Up != 200 {
		t.Fatalf("wrong default sample: %+v", defaultHost)
	}
	selected := read("D:", "ethernet")
	if selected.DiskName != "D:" || selected.Disk == nil || *selected.Disk != (PhoneSpace{Used: 50, Total: 500}) ||
		selected.Down == nil || *selected.Down != 0 || selected.Up == nil || *selected.Up != 20 {
		t.Fatalf("wrong selected sample: %+v", selected)
	}
	all := read("all", "wifi")
	if all.DiskName != "all" || all.Disk == nil || *all.Disk != (PhoneSpace{Used: 250, Total: 750}) || all.Down != nil || all.Up != nil {
		t.Fatalf("wrong aggregate disk or disconnected network: %+v", all)
	}
	missing := read("E:", "missing")
	if missing.DiskName != "E:" || missing.Disk != nil || missing.Down != nil || missing.Up != nil {
		t.Fatalf("missing selection should not fall back to unrelated hardware: %+v", missing)
	}
}
