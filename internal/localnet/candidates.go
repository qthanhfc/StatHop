package localnet

import (
	"net"
	"net/netip"
	"slices"
)

type Candidate struct {
	Name   string
	IP     netip.Addr
	Subnet netip.Prefix
}

func Candidates() ([]Candidate, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var networks []Candidate
	seen := make(map[netip.Addr]bool)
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
			ip := prefix.Addr()
			if err != nil || !ip.Is4() || !ip.IsPrivate() || seen[ip] {
				continue
			}
			networks = append(networks, Candidate{Name: nic.Name, IP: ip, Subnet: prefix.Masked()})
			seen[ip] = true
		}
	}

	// A connected UDP socket asks the OS for its preferred route without sending.
	probe, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:9")))
	if err == nil {
		preferred := probe.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
		probe.Close()
		if index := slices.IndexFunc(networks, func(candidate Candidate) bool { return candidate.IP == preferred }); index > 0 {
			networks[0], networks[index] = networks[index], networks[0]
		}
	}
	return networks, nil
}
