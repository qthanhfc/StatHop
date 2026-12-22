//go:build windows

package overview

import (
	"math"
	"net"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var hostKernel = windows.NewLazySystemDLL("kernel32.dll")
var hostTimes = hostKernel.NewProc("GetSystemTimes")
var hostMemory = hostKernel.NewProc("GlobalMemoryStatusEx")
var hostUptime = hostKernel.NewProc("GetTickCount64")
var hostPower = hostKernel.NewProc("GetSystemPowerStatus")

type HostSnapshot struct {
	At                      time.Time
	CPU                     float64
	CPUOK                   bool
	CPUs                    int
	MemoryUsed, MemoryTotal uint64
	Storage                 []HostDisk
	Network                 HostNetwork
	Uptime                  time.Duration
	Battery                 *HostBattery
}

type HostDisk struct {
	Name             string
	Total, Available uint64
}
type HostNetwork struct {
	Known, RateOK          bool
	Active, WiFi, Ethernet int
	Down, Up               float64 // Bytes per second on active physical adapters.
	Adapters               []HostAdapter
}
type HostAdapter struct {
	ID, Name       string
	Active, RateOK bool
	Down, Up       float64
}
type HostBattery struct {
	Percent    uint8
	OnAC, ACOK bool
}
type cpuTime struct{ idle, kernel, user uint64 }
type netCounter struct{ in, out uint64 }

// HostSampler must be owned by one goroutine. It only reads system counters;
// it does not change network settings or require administrative access.
type HostSampler struct {
	lastCPU     cpuTime
	cpuOK       bool
	lastNet     map[uint64]netCounter
	netAt       time.Time
	netComplete bool
}
type memoryEx struct {
	Length, Load                                                                                 uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage, TotalVirtual, AvailVirtual, AvailExtendedVirtual uint64
}
type powerStatus struct {
	ACLineStatus, BatteryFlag, BatteryLifePercent, SystemStatusFlag uint8
	BatteryLifeTime, BatteryFullLifeTime                            uint32
}

func filetimeTicks(f windows.Filetime) uint64 {
	return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime)
}

func utilization(before, after cpuTime) (float64, bool) {
	if after.idle < before.idle || after.kernel < before.kernel || after.user < before.user {
		return 0, false
	}
	idle := after.idle - before.idle
	total := (after.kernel - before.kernel) + (after.user - before.user)
	if total == 0 || idle > total {
		return 0, false
	}
	return 100 * float64(total-idle) / float64(total), true
}

func (s *HostSampler) Read() HostSnapshot {
	now := time.Now()
	x := HostSnapshot{At: now, CPUs: runtime.NumCPU()}
	var idle, kernel, user windows.Filetime
	if ok, _, _ := hostTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok != 0 {
		next := cpuTime{filetimeTicks(idle), filetimeTicks(kernel), filetimeTicks(user)}
		if s.cpuOK {
			x.CPU, x.CPUOK = utilization(s.lastCPU, next)
		}
		s.lastCPU, s.cpuOK = next, true
	} else {
		s.cpuOK = false
	}

	m := memoryEx{Length: uint32(unsafe.Sizeof(memoryEx{}))}
	if ok, _, _ := hostMemory.Call(uintptr(unsafe.Pointer(&m))); ok != 0 && m.TotalPhys > 0 && m.AvailPhys <= m.TotalPhys {
		x.MemoryTotal = m.TotalPhys
		x.MemoryUsed = m.TotalPhys - m.AvailPhys
	}
	if ms, _, _ := hostUptime.Call(); uint64(ms) < uint64(math.MaxInt64/int64(time.Millisecond)) {
		x.Uptime = time.Duration(ms) * time.Millisecond
	}
	var p powerStatus
	if ok, _, _ := hostPower.Call(uintptr(unsafe.Pointer(&p))); ok != 0 && p.BatteryFlag != 255 && p.BatteryFlag&128 == 0 && p.BatteryLifePercent <= 100 {
		x.Battery = &HostBattery{p.BatteryLifePercent, p.ACLineStatus == 1, p.ACLineStatus <= 1}
	}
	x.Storage = readHostDisks()
	x.Network = s.readNetwork(now)
	return x
}
func readHostDisks() []HostDisk {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var disks []HostDisk
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		name := string(rune('A'+i)) + ":"
		root := []uint16{uint16('A' + i), ':', '\\', 0}
		if windows.GetDriveType(&root[0]) != windows.DRIVE_FIXED {
			continue
		}
		var free, total uint64
		if err := windows.GetDiskFreeSpaceEx(&root[0], &free, &total, nil); err == nil && total > 0 && free <= total {
			disks = append(disks, HostDisk{name, total, free})
		}
	}
	return disks
}
func networkWindow(elapsed time.Duration) bool {
	return elapsed > 0 && elapsed <= 15*time.Second
}

func networkDelta(older, newer netCounter) (in, out float64, ok bool) {
	if newer.in < older.in || newer.out < older.out {
		return 0, 0, false
	}
	return float64(newer.in - older.in), float64(newer.out - older.out), true
}

func networkRates(before, after map[uint64]netCounter, elapsed time.Duration) (down, up float64, ok bool) {
	if len(before) != len(after) || len(after) == 0 || !networkWindow(elapsed) {
		return 0, 0, false
	}
	for key, newer := range after {
		older, found := before[key]
		in, out, valid := networkDelta(older, newer)
		if !found || !valid {
			return 0, 0, false
		}
		down += in
		up += out
	}
	return down / elapsed.Seconds(), up / elapsed.Seconds(), true
}
func (s *HostSampler) readNetwork(now time.Time) HostNetwork {
	var x HostNetwork
	ifaces, err := net.Interfaces()
	if err != nil {
		s.lastNet = nil
		s.netComplete = false
		return x
	}
	latest := map[uint64]netCounter{}
	complete := true
	elapsed := now.Sub(s.netAt)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		row := windows.MibIfRow2{InterfaceIndex: uint32(iface.Index)}
		if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row) != nil {
			if iface.Flags&net.FlagUp != 0 {
				complete = false
			}
			continue
		}
		if row.InterfaceAndOperStatusFlags&1 == 0 {
			continue
		}
		adapter := HostAdapter{ID: row.InterfaceGuid.String(), Name: iface.Name,
			Active: iface.Flags&net.FlagUp != 0 && row.OperStatus == windows.IfOperStatusUp}
		if adapter.Active {
			x.Active++
			switch row.Type {
			case windows.IF_TYPE_IEEE80211:
				x.WiFi++
			case windows.IF_TYPE_ETHERNET_CSMACD:
				x.Ethernet++
			}
			next := netCounter{row.InOctets, row.OutOctets}
			latest[row.InterfaceLuid] = next
			if prev, ok := s.lastNet[row.InterfaceLuid]; ok && networkWindow(elapsed) {
				in, out, valid := networkDelta(prev, next)
				adapter.Down, adapter.Up, adapter.RateOK = in/elapsed.Seconds(), out/elapsed.Seconds(), valid
			}
		}
		if row.InterfaceGuid != (windows.GUID{}) {
			x.Adapters = append(x.Adapters, adapter)
		}
	}
	slices.SortFunc(x.Adapters, func(a, b HostAdapter) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	x.Known = complete || x.Active > 0
	if complete && s.netComplete {
		x.Down, x.Up, x.RateOK = networkRates(s.lastNet, latest, elapsed)
	}
	s.lastNet, s.netAt, s.netComplete = latest, now, complete
	return x
}
