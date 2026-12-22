package phonemic

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
)

// Listener accepts one phone with a short-lived pairing link.
type Listener struct {
	socket *net.TCPListener
	pair   Pairing
}

func Listen(ip netip.Addr) (*Listener, error) {
	if !ip.Is4() || !ip.IsPrivate() {
		return nil, errors.New("select a private IPv4 address")
	}
	pair, err := NewPairing()
	if err != nil {
		return nil, err
	}
	socket, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, 0)))
	if err != nil {
		return nil, err
	}
	_ = socket.SetDeadline(pair.Expires)
	return &Listener{socket: socket, pair: pair}, nil
}

func (l *Listener) Link() string {
	return l.pair.Link(l.socket.Addr().(*net.TCPAddr).AddrPort())
}

func (l *Listener) Close() { _ = l.socket.Close() }

func (l *Listener) Serve(ctx context.Context, write func([]byte) error, connected func()) error {
	defer l.Close()
	defer context.AfterFunc(ctx, l.Close)()
	for ctx.Err() == nil {
		raw, err := l.socket.AcceptTCP()
		if err != nil {
			return err
		}
		if !raw.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap().IsPrivate() {
			_ = raw.Close()
			continue
		}
		stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
		conn, err := l.pair.Accept(raw)
		if err != nil {
			stop()
			_ = raw.Close()
			continue
		}
		defer stop()
		defer conn.Close()
		l.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		connected()
		err = Receive(conn, write)
		var timeout net.Error
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || (errors.As(err, &timeout) && timeout.Timeout()) {
			return nil
		}
		return err
	}
	return ctx.Err()
}
