package phonemic

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

// Listener accepts one phone with a short-lived pairing link. The same phone
// can come back for a short time after its connection drops.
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

// State reports what the phone's connection is doing.
type State int

const (
	Live State = iota
	// Reconnecting means the connection dropped without the phone ending it.
	Reconnecting
)

// watchedConn tells a lost connection from one that the app closed. crypto/tls
// reports both as io.EOF, but only a lost one shows an error on the socket.
type watchedConn struct {
	net.Conn
	lost atomic.Bool
}

func (c *watchedConn) Read(data []byte) (int, error) {
	n, err := c.Conn.Read(data)
	if err != nil {
		c.lost.Store(true)
	}
	return n, err
}

// sayGoodbye tells the phone that this PC ended the microphone, so the app does
// not try to reconnect.
func sayGoodbye(conn *tls.Conn) {
	_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
	_, _ = conn.Write([]byte{0})
	_ = conn.Close()
}

// ResumeWindow is how long the same phone can return with the same link after
// its connection drops.
const ResumeWindow = 2 * time.Minute

// Serve plays sound from the first phone that has the link. It returns nil when
// that phone stops or does not come back, and an error when the link expires
// unused or the audio device fails.
func (l *Listener) Serve(ctx context.Context, write func([]byte) error, changed func(State)) error {
	return l.serve(ctx, write, changed, ResumeWindow)
}

func (l *Listener) serve(ctx context.Context, write func([]byte) error, changed func(State), window time.Duration) error {
	defer l.Close()
	defer context.AfterFunc(ctx, l.Close)()
	var phone netip.Addr
	for ctx.Err() == nil {
		raw, err := l.socket.AcceptTCP()
		if err != nil {
			var timeout net.Error
			if phone.IsValid() && errors.As(err, &timeout) && timeout.Timeout() {
				return nil
			}
			return err
		}
		from := raw.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
		// Once a phone is linked, only that phone may use the link again.
		if !from.IsPrivate() && !from.IsLoopback() || phone.IsValid() && from != phone {
			_ = raw.Close()
			continue
		}
		network := &watchedConn{Conn: raw}
		stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
		conn, err := l.pair.Accept(network)
		stop()
		if err != nil {
			_ = raw.Close()
			continue
		}
		phone = from
		changed(Live)
		stop = context.AfterFunc(ctx, func() { sayGoodbye(conn) })
		err = Receive(conn, write)
		stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var output outputError
		switch {
		case errors.As(err, &output):
			sayGoodbye(conn)
			return output.error
		case errors.Is(err, io.EOF) && !network.lost.Load():
			// The app closes TLS properly only when the person stops the mic.
			_ = conn.Close()
			return nil
		}
		_ = conn.Close()
		l.pair.Expires = time.Now().Add(window)
		_ = l.socket.SetDeadline(l.pair.Expires)
		changed(Reconnecting)
	}
	return ctx.Err()
}
