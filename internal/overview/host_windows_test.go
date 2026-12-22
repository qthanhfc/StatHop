package overview

import (
	"testing"
	"time"
)

func TestHostCPUCalculations(t *testing.T) {
	p := cpuTime{100, 140, 60}
	n := cpuTime{130, 190, 70}
	if val, ok := utilization(p, n); !ok || val != 50 {
		t.Fatalf("got %v %v; want 50%%", val, ok)
	}
	for _, invalid := range []cpuTime{p, {30, 190, 70}, {500, 190, 70}} {
		if _, ok := utilization(p, invalid); ok {
			t.Fatalf("invalid sample: %+v", invalid)
		}
	}
}
func TestHostNetworkRateAndCounterReset(t *testing.T) {
	from := map[uint64]netCounter{1: {1000, 200}, 2: {100, 400}}
	to := map[uint64]netCounter{1: {3000, 400}, 2: {1100, 600}}
	if down, up, ok := networkRates(from, to, 2*time.Second); !ok || down != 1500 || up != 200 {
		t.Fatalf("rates: %v %v %v", down, up, ok)
	}
	if _, _, ok := networkRates(from, to, 20*time.Second); ok {
		t.Fatal("old sample accepted")
	}
	delete(to, 2)
	if _, _, ok := networkRates(from, to, time.Second); ok {
		t.Fatal("removed adapter accepted")
	}
	to[2] = netCounter{13, 100}
	if _, _, ok := networkRates(from, to, time.Second); ok {
		t.Fatal("reset counter accepted")
	}
}
func TestWindowsHostSnapshot(t *testing.T) {
	var s HostSampler
	prev := s.Read()
	if prev.CPUOK {
		t.Fatal("initial CPU sample must not assert zero load")
	}
	time.Sleep(150 * time.Millisecond)
	x := s.Read()
	if !x.CPUOK || x.CPU < 0 || x.CPU > 100 || x.CPUs < 1 {
		t.Fatalf("invalid CPU snapshot: %+v", x)
	}
	if x.MemoryTotal == 0 || x.MemoryUsed > x.MemoryTotal || x.Uptime <= 0 {
		t.Fatalf("invalid host snapshot: %+v", x)
	}
	if len(x.Storage) == 0 {
		t.Fatal("no fixed volumes reported")
	}
	for _, v := range x.Storage {
		if v.Total == 0 || v.Available > v.Total {
			t.Fatalf("invalid volume: %+v", v)
		}
	}
	t.Logf("CPU/RAM/uptime available; fixed volumes: %d; physical adapters: %d; interface rate available: %t; battery available: %t", len(x.Storage), x.Network.Active, x.Network.RateOK, x.Battery != nil)
}
