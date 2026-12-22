package adblock

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"
)

//go:embed wifi_firewall_windows.ps1
var wifiFirewallScript string

var (
	ErrWiFiAddress        = errors.New("the SyncVoice network has no private IPv4 address")
	ErrWiFiPrivateNetwork = errors.New("the selected Windows network is not Private")
)

type wifiShare struct {
	address  netip.Addr
	resolver *resolver
	listener *dnsListeners
	firewall *guard
}

type WiFiShareState struct {
	Address        netip.Addr
	Paused         time.Time
	BlockedQueries uint64
}

func (f *WindowsFilter) WiFiShareState() WiFiShareState {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.wifi == nil || f.wifi.firewall.stopped() {
		return WiFiShareState{}
	}
	state := WiFiShareState{Address: f.wifi.address, BlockedQueries: f.wifi.resolver.blockedQueries.Load()}
	if time.Now().Before(f.until) {
		state.Paused = f.until
	}
	return state
}

func (f *WindowsFilter) EnableWiFiShare(owner uintptr, ip netip.Addr) error {
	f.operation.Lock()
	defer f.operation.Unlock()
	if f.closed {
		return errors.New("the DNS filter is closing")
	}
	if f.wifi != nil {
		if !f.wifi.firewall.stopped() && f.wifi.address == ip {
			return nil
		}
		if err := f.stopWiFiShare(); err != nil {
			return err
		}
	}
	index, subnet, err := wifiNetwork(ip)
	if err != nil {
		return err
	}
	f.mu.Lock()
	allowed, loadErr := slices.Clone(f.allowed), f.loadErr
	f.mu.Unlock()
	if loadErr != nil {
		return fmt.Errorf("load saved DNS allowlist: %w", loadErr)
	}
	upstreams, err := f.wifiUpstreams()
	if err != nil {
		return err
	}
	address := netip.AddrPortFrom(ip, 53)
	upstreams = slices.DeleteFunc(upstreams, func(server string) bool { return server == address.String() })
	r := newResolver(upstreams, allowed)
	if !r.upstreamReachable() {
		return fmt.Errorf("%w: the existing DNS servers did not answer the connectivity check", errDNSNetwork)
	}
	// The adapter index and addresses are validated numbers, assembled before elevation.
	settings := fmt.Sprintf("$ifIndex=%d\n$localAddress='%s'\n$network='%s'\n$prefixBits=%d\n",
		index, ip, subnet, subnet.Bits())
	firewall, err := launchNetworkGuard(owner, "WiFiDNS", settings+wifiFirewallScript)
	if err != nil {
		return err
	}
	if err := firewall.awaitReady(); err != nil {
		_ = firewall.restore()
		firewall.close()
		return err
	}
	listener, err := listenWiFi(r, address, subnet)
	if err != nil {
		restoreErr := firewall.restore()
		firewall.close()
		return errors.Join(fmt.Errorf("open Wi-Fi DNS port 53: %w", err), restoreErr)
	}
	share := &wifiShare{address: ip, resolver: r, listener: listener, firewall: firewall}
	f.mu.Lock()
	r.setPolicy(f.allowed, f.until)
	f.wifi = share
	f.mu.Unlock()
	go f.watchWiFiShare(share)
	return nil
}

func (f *WindowsFilter) wifiUpstreams() ([]string, error) {
	if f.resolver != nil {
		return slices.Clone(f.resolver.upstreams), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	defer cancel()
	entries, err := inspectDNS(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := preparePlan(entries)
	return plan.upstreams, err
}

func wifiNetwork(ip netip.Addr) (int, netip.Prefix, error) {
	if !ip.Is4() || !ip.IsPrivate() {
		return 0, netip.Prefix{}, ErrWiFiAddress
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return 0, netip.Prefix{}, err
	}
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := nic.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr() == ip && isPrivateSubnet(ip, prefix) {
				return nic.Index, prefix.Masked(), nil
			}
		}
	}
	return 0, netip.Prefix{}, ErrWiFiAddress
}

func (f *WindowsFilter) DisableWiFiShare() error {
	f.operation.Lock()
	defer f.operation.Unlock()
	return f.stopWiFiShare()
}

// The operation lock serializes listener and firewall changes.
func (f *WindowsFilter) stopWiFiShare() error {
	f.mu.Lock()
	share := f.wifi
	f.wifi = nil
	f.clearPauseIfIdle()
	f.mu.Unlock()
	if share == nil {
		return nil
	}
	share.listener.close()
	err := share.firewall.restore()
	share.firewall.close()
	return err
}

func (f *WindowsFilter) watchWiFiShare(share *wifiShare) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		f.operation.Lock()
		current := f.wifi == share
		stopped := current && share.firewall.stopped()
		if stopped {
			_ = f.stopWiFiShare()
		}
		f.operation.Unlock()
		if !current || stopped {
			return
		}
	}
}
