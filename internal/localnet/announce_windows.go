package localnet

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/brutella/dnssd"
)

// Announce publishes the stable name only on the interface selected in
// StatHop, with the exact IPv4 address on which the receiver is listening.
func Announce(network Candidate, hostname string, port uint16, failed func(error)) (context.CancelFunc, error) {
	nic, err := net.InterfaceByName(network.Name)
	if err != nil {
		return nil, err
	}
	if nic.Flags&net.FlagMulticast == 0 {
		return nil, errors.New("this network interface does not support multicast DNS")
	}
	label := strings.TrimSuffix(hostname, ".local")
	service, err := dnssd.NewService(dnssd.Config{
		Name: label, Type: "_http._tcp", Domain: "local", Host: label, Port: int(port),
		IPs: []net.IP{net.IP(network.IP.AsSlice())}, Ifaces: []string{nic.Name},
	})
	if err != nil {
		return nil, err
	}
	responder, err := dnssd.NewResponder()
	if err != nil {
		return nil, err
	}
	if _, err := responder.Add(service); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		if err := responder.Respond(ctx); err != nil && ctx.Err() == nil && failed != nil {
			failed(err)
		}
	}()
	return cancel, nil
}
