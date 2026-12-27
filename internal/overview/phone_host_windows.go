//go:build windows

package overview

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"stathop/internal/userdata"
)

func (x HostSnapshot) PhoneHost(name, system string, sensors PhoneSensors, diskName, adapterID string) PhoneHost {
	out := PhoneHost{Name: name, OS: system, Updated: x.At, PhoneSensors: sensors}
	if diskName != "C:" {
		out.DiskName = diskName
	}
	if x.At.IsZero() {
		return out
	}
	uptime := x.Uptime.Seconds()
	out.UptimeSeconds = &uptime
	if x.CPUOK {
		out.CPU = &x.CPU
	}
	if x.MemoryTotal > 0 {
		out.Memory = &PhoneSpace{Used: x.MemoryUsed, Total: x.MemoryTotal}
	}
	if adapterID == "auto" {
		if x.Network.RateOK {
			out.Down, out.Up = &x.Network.Down, &x.Network.Up
		}
	} else {
		for _, adapter := range x.Network.Adapters {
			if adapter.ID == adapterID && adapter.RateOK {
				out.Down, out.Up = &adapter.Down, &adapter.Up
				break
			}
		}
	}
	var space PhoneSpace
	for _, disk := range x.Storage {
		if diskName == "all" || disk.Name == diskName {
			space.Total += disk.Total
			space.Used += disk.Total - disk.Available
		}
	}
	if space.Total > 0 {
		out.Disk = &space
	}
	return out
}

func WindowsDashboardOS() string {
	v := windows.RtlGetVersion()
	if v.ProductType != 1 {
		return "Windows Server"
	}
	if v.MajorVersion == 10 {
		if v.BuildNumber >= 22000 {
			return "Win 11"
		}
		return "Win 10"
	}
	return "Windows"
}

type hardwareSensor struct {
	Name, SensorType, Parent string
	Value                    *float64
}

func ReadPhoneSensors(ctx context.Context) PhoneSensors {
	userConfig, _ := os.UserConfigDir()
	programFiles, _ := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, windows.KF_FLAG_DONT_VERIFY)
	out := applyPhoneSensorSnapshots(readWMIPhoneSensors(ctx), userConfig, programFiles, time.Now())
	if ctx.Err() == nil && (out.GPU == nil || out.Temperature == nil || out.FanRPM == nil) {
		amd := readAMDPhoneSensors()
		if out.GPU == nil {
			out.GPU, out.GPUMemory = amd.GPU, amd.GPUMemory
			if out.GPU != nil {
				out.GPUReader = "amd"
			}
		}
		if out.Temperature == nil && amd.Temperature != nil {
			out.Temperature, out.TemperatureSource = amd.Temperature, "gpu"
			out.TemperatureReader = "amd"
			out.TemperatureAt = time.Now()
		}
		if out.FanRPM == nil && amd.FanRPM != nil {
			out.FanRPM, out.FanSource = amd.FanRPM, "gpu"
			out.FanReader = "amd"
		}
	}
	return out
}

func applyPhoneSensorSnapshots(out PhoneSensors, userConfig, programFiles string, now time.Time) PhoneSensors {
	for _, location := range []struct{ root, folder, reader string }{
		{userConfig, "SyncVoice", "file"}, // Readers set up before the app had its name.
		{userConfig, "StatHop", "file"},
		{programFiles, "SyncVoice Hardware Monitor", "hardware-monitor"},
		{programFiles, "StatHop Hardware Monitor", "hardware-monitor"},
	} {
		if location.root == "" {
			continue
		}
		local := readLocalPhoneSensors(filepath.Join(location.root, location.folder, "hardware-sensors.json"), now)
		if local.Temperature != nil {
			out.Temperature, out.TemperatureSource = local.Temperature, local.TemperatureSource
			out.TemperatureReader, out.TemperatureAt = location.reader, local.TemperatureAt
		}
		if local.FanRPM != nil {
			out.FanRPM, out.FanSource = local.FanRPM, local.FanSource
			out.FanReader = location.reader
		}
	}
	return out
}

func readLocalPhoneSensors(path string, now time.Time) PhoneSensors {
	var data struct {
		Updated time.Time        `json:"updated"`
		Sensors []hardwareSensor `json:"sensors"`
	}
	if !readPhoneJSON(path, 32<<10, &data) {
		return PhoneSensors{}
	}
	if age := now.Sub(data.Updated); age < -time.Second || age > 25*time.Second {
		return PhoneSensors{}
	}
	out := phoneSensorsFromHardware(data.Sensors)
	if out.Temperature != nil {
		out.TemperatureAt = data.Updated
	}
	return out
}

// LibreHardwareMonitor provides local sensor readings through WMI while it is running.
func readWMIPhoneSensors(ctx context.Context) PhoneSensors {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return PhoneSensors{}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	const script = `$sensors = @(Get-CimInstance -Namespace root/LibreHardwareMonitor -ClassName Sensor -ErrorAction SilentlyContinue | Select-Object Name,SensorType,Parent,Value)
$clock = Get-CimInstance -ClassName Win32_Processor -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty CurrentClockSpeed
ConvertTo-Json -Compress -InputObject @{Sensors=$sensors; Clock=$clock}`
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	configureCommand(cmd)
	b, err := cmd.Output()
	var data struct {
		Sensors []hardwareSensor
		Clock   float64
	}
	if err != nil || json.Unmarshal(b, &data) != nil {
		return PhoneSensors{}
	}
	out := phoneSensorsFromHardware(data.Sensors)
	if out.GPU != nil {
		out.GPUReader = "wmi"
	}
	if out.Temperature != nil {
		out.TemperatureReader, out.TemperatureAt = "wmi", time.Now()
	}
	if out.FanRPM != nil {
		out.FanReader = "wmi"
	}
	if data.Clock > 0 && data.Clock <= 10000 {
		ghz := data.Clock / 1000
		out.CPUClockGHz = &ghz
	}
	return out
}

func phoneSensorsFromHardware(sensors []hardwareSensor) PhoneSensors {
	var out PhoneSensors
	var gpu string
	for _, s := range sensors {
		if !validSensor(s.Value, 100) || s.SensorType != "Load" || s.Name != "GPU Core" {
			continue
		}
		if out.GPU == nil || *s.Value > *out.GPU {
			gpu, out.GPU = s.Parent, s.Value
		}
	}
	var gpuUsed, gpuTotal *float64
	for _, s := range sensors {
		switch {
		case s.SensorType == "Temperature" && strings.Contains(s.Parent, "cpu") &&
			(s.Name == "CPU Package" || s.Name == "Core (Tctl/Tdie)") && validSensor(s.Value, 150):
			if out.Temperature == nil || *s.Value > *out.Temperature {
				out.Temperature = s.Value
				out.TemperatureSource = "cpu"
			}
		case s.SensorType == "Fan" && validSensor(s.Value, 30000):
			if out.FanRPM == nil || *s.Value > *out.FanRPM {
				out.FanRPM = s.Value
				out.FanSource = ""
				if strings.HasPrefix(s.Parent, "/gpu") {
					out.FanSource = "gpu"
				} else if strings.HasPrefix(s.Parent, "/lpc/") {
					out.FanSource = "board"
				}
			}
		case gpu != "" && s.Parent == gpu && s.SensorType == "SmallData" && validSensor(s.Value, 1e6):
			switch s.Name {
			case "GPU Memory Used":
				gpuUsed = s.Value
			case "GPU Memory Total":
				gpuTotal = s.Value
			}
		}
	}
	if gpuTotal != nil && gpuUsed != nil && *gpuTotal > 0 && *gpuUsed <= *gpuTotal {
		out.GPUMemory = &PhoneSpace{Used: uint64(*gpuUsed * (1 << 20)), Total: uint64(*gpuTotal * (1 << 20))}
	}
	return out
}

func validSensor(value *float64, maximum float64) bool {
	return value != nil && !math.IsNaN(*value) && *value >= 0 && *value <= maximum
}

func PhoneAIPath() string { return userdata.FromOthers("phone-ai-usage.json") }
