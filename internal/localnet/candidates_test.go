package localnet

import (
	"net"
	"testing"
)

func TestOnlyInternet(t *testing.T) {
	for name, tc := range map[string]struct {
		addresses []string
		want      bool
	}{
		"rented server":        {[]string{"127.0.0.1/8", "::1/128", "203.0.113.9/24", "2001:db8::1/64"}, true},
		"home":                 {[]string{"127.0.0.1/8", "192.168.1.20/24"}, false},
		"server and local":     {[]string{"203.0.113.9/24", "10.0.0.4/24"}, false},
		"cable unplugged":      {[]string{"127.0.0.1/8", "169.254.10.3/16", "fe80::1/64"}, false},
		"no network interface": {nil, false},
	} {
		var addresses []net.Addr
		for _, text := range tc.addresses {
			ip, network, err := net.ParseCIDR(text)
			if err != nil {
				t.Fatal(err)
			}
			addresses = append(addresses, &net.IPNet{IP: ip, Mask: network.Mask})
		}
		if got := onlyInternet(addresses); got != tc.want {
			t.Errorf("%s = %v", name, got)
		}
	}
}
