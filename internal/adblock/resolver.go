package adblock

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/miekg/dns"
)

//go:embed adaway.hosts
var defaultHosts string

const MaxAllowlistBytes = 64 << 10

type domainSet map[string]struct{}

type filterPolicy struct {
	allowed    domainSet
	pauseUntil time.Time
}

type resolver struct {
	blocked        domainSet
	upstreams      []string
	policy         atomic.Pointer[filterPolicy]
	inFlight       chan struct{}
	blockedQueries atomic.Uint64
}

func newResolver(upstreams []string, allowed []string) *resolver {
	r := &resolver{
		blocked:   make(domainSet),
		upstreams: upstreams,
		inFlight:  make(chan struct{}, 128),
	}
	for line := range strings.SplitSeq(defaultHosts, "\n") {
		fields := strings.Fields(strings.SplitN(line, "#", 2)[0])
		for _, field := range fields[min(1, len(fields)):] {
			if name, ok := domain(field); ok {
				r.blocked[name] = struct{}{}
			}
		}
	}
	r.setPolicy(allowed, time.Time{})
	return r
}

// An entry covers the named domain and its subdomains. Match only at label
// boundaries so that allowing example.com never also allows anotherexample.com.
func (set domainSet) includes(name string) bool {
	for {
		if _, ok := set[name]; ok {
			return true
		}
		_, remainder, found := strings.Cut(name, ".")
		if !found {
			return false
		}
		name = remainder
	}
}

func ParseAllowlist(text string) ([]string, error) {
	if len(text) > MaxAllowlistBytes {
		return nil, errors.New("allowlist exceeds 64 KiB")
	}
	names := make(domainSet)
	for index, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, ok := domain(line)
		if !ok {
			return nil, fmt.Errorf("invalid domain on line %d", index+1)
		}
		names[name] = struct{}{}
	}
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	slices.Sort(result)
	return result, nil
}

func domain(value string) (string, bool) {
	name := strings.ToLower(strings.TrimSuffix(value, "."))
	if len(name) > 253 || !strings.Contains(name, ".") {
		return "", false
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return "", false
	}
	for label := range strings.SplitSeq(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for _, char := range label {
			if !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-') {
				return "", false
			}
		}
	}
	return name, true
}

func (r *resolver) setPolicy(allowed []string, until time.Time) {
	names := make(domainSet, len(allowed))
	for _, name := range allowed {
		names[name] = struct{}{}
	}
	r.policy.Store(&filterPolicy{allowed: names, pauseUntil: until})
}

func (r *resolver) ServeDNS(w dns.ResponseWriter, request *dns.Msg) {
	if request.Opcode != dns.OpcodeQuery || len(request.Question) != 1 {
		reply(w, request, dns.RcodeFormatError)
		return
	}
	question := request.Question[0]
	name := strings.ToLower(strings.TrimSuffix(question.Name, "."))
	policy := r.policy.Load()
	filter := !time.Now().Before(policy.pauseUntil) && !policy.allowed.includes(name)
	if filter && r.blocked.includes(name) {
		r.blockQuery(w, request)
		return
	}
	select {
	case r.inFlight <- struct{}{}:
		defer func() { <-r.inFlight }()
	default:
		reply(w, request, dns.RcodeServerFailure)
		return
	}
	network := "udp"
	if _, ok := w.RemoteAddr().(*net.TCPAddr); ok {
		network = "tcp"
	}
	response := r.forward(request, network)
	if response == nil {
		reply(w, request, dns.RcodeServerFailure)
		return
	}
	if filter && !response.Truncated {
		for _, record := range response.Answer {
			if alias, ok := record.(*dns.CNAME); ok {
				target := strings.ToLower(strings.TrimSuffix(alias.Target, "."))
				if r.blocked.includes(target) && !policy.allowed.includes(target) {
					r.blockQuery(w, request)
					return
				}
			}
		}
	}
	_ = w.WriteMsg(response)
}

func (r *resolver) blockQuery(w dns.ResponseWriter, request *dns.Msg) {
	r.blockedQueries.Add(1)
	reply(w, request, dns.RcodeNameError)
}

func (r *resolver) forward(request *dns.Msg, network string) *dns.Msg {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client := dns.Client{Net: network, Timeout: 1400 * time.Millisecond, UDPSize: 4096}
	question := request.Question[0]
	for _, upstream := range r.upstreams {
		response, _, err := client.ExchangeContext(ctx, request, upstream)
		if err != nil || !response.Response || response.Opcode != request.Opcode || len(response.Question) != 1 {
			continue
		}
		returned := response.Question[0]
		if returned.Qtype != question.Qtype || returned.Qclass != question.Qclass || !strings.EqualFold(returned.Name, question.Name) {
			continue
		}
		if response.Rcode == dns.RcodeServerFailure || response.Rcode == dns.RcodeRefused {
			continue
		}
		return response
	}
	return nil
}

func (r *resolver) upstreamReachable() bool {
	probe := new(dns.Msg)
	probe.SetQuestion("example.com.", dns.TypeA)
	response := r.forward(probe, "udp")
	return response != nil && response.Rcode == dns.RcodeSuccess
}

func reply(w dns.ResponseWriter, request *dns.Msg, code int) {
	message := new(dns.Msg)
	message.SetRcode(request, code)
	message.RecursionAvailable = true
	_ = w.WriteMsg(message)
}

type dnsListeners struct {
	servers []*dns.Server
}

func listenLocal(handler dns.Handler, addresses ...netip.AddrPort) (*dnsListeners, error) {
	for _, address := range addresses {
		if !address.Addr().IsLoopback() {
			return nil, errors.New("DNS listener must use a loopback address")
		}
	}
	return listenDNS(handler, addresses...)
}

func listenDNS(handler dns.Handler, addresses ...netip.AddrPort) (*dnsListeners, error) {
	listeners := new(dnsListeners)
	for _, address := range addresses {
		packet, err := net.ListenPacket("udp", address.String())
		if err != nil {
			listeners.close()
			return nil, err
		}
		stream, err := net.Listen("tcp", packet.LocalAddr().String())
		if err != nil {
			packet.Close()
			listeners.close()
			return nil, err
		}
		for _, server := range []*dns.Server{
			{PacketConn: packet, Handler: handler, UDPSize: 4096},
			{Listener: stream, Handler: handler, ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second},
		} {
			started := make(chan error, 1)
			server.NotifyStartedFunc = func() { started <- nil }
			go func() {
				if err := server.ActivateAndServe(); err != nil {
					select {
					case started <- err:
					default:
					}
				}
			}()
			if err := <-started; err != nil {
				listeners.close()
				packet.Close()
				stream.Close()
				return nil, err
			}
			listeners.servers = append(listeners.servers, server)
		}
	}
	return listeners, nil
}

func (l *dnsListeners) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, server := range l.servers {
		_ = server.ShutdownContext(ctx)
	}
}
