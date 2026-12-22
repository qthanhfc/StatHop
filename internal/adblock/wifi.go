package adblock

import (
	"errors"
	"net"
	"net/netip"

	"github.com/miekg/dns"
)

var privateIPv4 = [...]netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

func isPrivateSubnet(ip netip.Addr, subnet netip.Prefix) bool {
	if !ip.Is4() || !subnet.Contains(ip) {
		return false
	}
	for _, network := range privateIPv4 {
		if network.Contains(ip) && subnet.Bits() >= network.Bits() {
			return true
		}
	}
	return false
}

func listenWiFi(handler dns.Handler, address netip.AddrPort, subnet netip.Prefix) (*dnsListeners, error) {
	if !isPrivateSubnet(address.Addr(), subnet) {
		return nil, errors.New("Wi-Fi DNS requires a private IPv4 subnet")
	}
	return listenDNS(withinSubnet(handler, subnet), address)
}

func withinSubnet(handler dns.Handler, subnet netip.Prefix) dns.Handler {
	return dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
		var peer netip.Addr
		switch address := w.RemoteAddr().(type) {
		case *net.UDPAddr:
			peer = address.AddrPort().Addr().Unmap()
		case *net.TCPAddr:
			peer = address.AddrPort().Addr().Unmap()
		}
		if subnet.Contains(peer) {
			handler.ServeDNS(w, request)
		}
	})
}
