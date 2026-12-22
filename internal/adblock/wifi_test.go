package adblock

import (
	"net"
	"net/netip"
	"testing"

	"github.com/miekg/dns"
)

func TestWiFiRequiresASubnetWithinPrivateIPv4(t *testing.T) {
	for _, test := range []struct {
		local   string
		network string
		allowed bool
	}{
		{"192.168.1.4", "192.168.1.0/24", true},
		{"192.168.1.4", "192.168.2.0/24", false},
		{"172.16.1.4", "172.16.0.0/12", true},
		{"10.1.2.4", "10.0.0.0/7", false},
		{"127.0.0.1", "127.0.0.0/8", false},
		{"192.0.2.4", "192.0.2.0/24", false},
		{"fd01::4", "fd01::/64", false},
	} {
		local, network := netip.MustParseAddr(test.local), netip.MustParsePrefix(test.network)
		if got := isPrivateSubnet(local, network); got != test.allowed {
			t.Errorf("isPrivateSubnet(%s, %s) = %t, want %t", local, network, got, test.allowed)
		}
	}
	address := netip.MustParseAddrPort("192.168.1.4:0")
	if listener, err := listenLocal(nil, address); err == nil {
		listener.close()
		t.Fatal("the Windows-only DNS listener accepted a LAN address")
	}
}

func TestWiFiDNSIgnoresPeersOutsideSelectedSubnet(t *testing.T) {
	queries := 0
	handler := withinSubnet(dns.HandlerFunc(func(dns.ResponseWriter, *dns.Msg) { queries++ }),
		netip.MustParsePrefix("192.168.1.0/24"))
	request := new(dns.Msg).SetQuestion("example.com.", dns.TypeA)
	for _, peer := range []net.Addr{
		&net.UDPAddr{IP: net.ParseIP("192.168.1.7"), Port: 1234},
		&net.TCPAddr{IP: net.ParseIP("192.168.1.8"), Port: 1234},
		&net.UDPAddr{IP: net.ParseIP("192.168.2.7"), Port: 1234},
		&net.TCPAddr{IP: net.ParseIP("8.8.8.8"), Port: 1234},
		&net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1234},
	} {
		handler.ServeDNS(dnsTestPeer{remote: peer}, request)
	}
	if queries != 2 {
		t.Fatalf("forwarded %d of five queries, want two from the LAN", queries)
	}
}

type dnsTestPeer struct {
	dns.ResponseWriter
	remote net.Addr
}

func (p dnsTestPeer) RemoteAddr() net.Addr { return p.remote }
