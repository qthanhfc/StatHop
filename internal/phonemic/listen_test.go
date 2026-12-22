package phonemic

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"
)

func testListener(t *testing.T) *Listener {
	t.Helper()
	pair, err := NewPairing()
	if err != nil {
		t.Fatal(err)
	}
	socket, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0")))
	if err != nil {
		t.Fatal(err)
	}
	return &Listener{socket: socket, pair: pair}
}

// testPhone returns the TLS connection and the socket under it, which lets a
// test drop the network without the goodbye that the app sends when it stops.
func testPhone(l *Listener, from string, token [TokenSize]byte) (*tls.Conn, net.Conn, error) {
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: time.Second}
	raw, err := dialer.Dial("tcp4", l.socket.Addr().String())
	if err != nil {
		return nil, nil, err
	}
	conn := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13})
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	var answer [1]byte
	if _, err = conn.Write(token[:]); err == nil {
		_, err = io.ReadFull(conn, answer[:])
	}
	if err != nil {
		raw.Close()
		return nil, nil, err
	}
	return conn, raw, nil
}

type servedMic struct {
	states chan State
	done   chan error
	mu     sync.Mutex
	frames int
}

func serveTestMic(ctx context.Context, l *Listener, window time.Duration, output error) *servedMic {
	mic := &servedMic{states: make(chan State, 8), done: make(chan error, 1)}
	go func() {
		mic.done <- l.serve(ctx, func([]byte) error {
			mic.mu.Lock()
			defer mic.mu.Unlock()
			mic.frames++
			return output
		}, func(state State) { mic.states <- state }, window)
	}()
	return mic
}

func (m *servedMic) expect(t *testing.T, want State) {
	t.Helper()
	select {
	case got := <-m.states:
		if got != want {
			t.Fatalf("state = %v, want %v", got, want)
		}
	case err := <-m.done:
		t.Fatalf("the microphone ended early: %v", err)
	case <-time.After(4 * time.Second):
		t.Fatalf("no state %v", want)
	}
}

func (m *servedMic) finish(t *testing.T) error {
	t.Helper()
	select {
	case err := <-m.done:
		return err
	case <-time.After(4 * time.Second):
		t.Fatal("the microphone did not end")
		return nil
	}
}

func TestMicResumesWithTheSameLinkAfterADrop(t *testing.T) {
	l := testListener(t)
	mic := serveTestMic(t.Context(), l, 3*time.Second, nil)
	conn, raw, err := testPhone(l, "127.0.0.1", l.pair.Token)
	if err != nil {
		t.Fatal(err)
	}
	mic.expect(t, Live)
	for range 2 {
		if _, err := conn.Write(make([]byte, FrameSize)); err != nil {
			t.Fatal(err)
		}
		raw.Close()
		mic.expect(t, Reconnecting)
		// Another device cannot take over, even with a copy of the link.
		if _, _, err := testPhone(l, "127.0.0.2", l.pair.Token); err == nil {
			t.Fatal("a second device resumed the microphone")
		}
		wrong := l.pair.Token
		wrong[0] ^= 1
		if _, _, err := testPhone(l, "127.0.0.1", wrong); err == nil {
			t.Fatal("a wrong token resumed the microphone")
		}
		if conn, raw, err = testPhone(l, "127.0.0.1", l.pair.Token); err != nil {
			t.Fatal(err)
		}
		mic.expect(t, Live)
	}
	if _, err := conn.Write(make([]byte, FrameSize)); err != nil {
		t.Fatal(err)
	}
	// Stopping on the phone ends the link at once.
	conn.Close()
	if err := mic.finish(t); err != nil {
		t.Fatal(err)
	}
	if _, _, err := testPhone(l, "127.0.0.1", l.pair.Token); err == nil {
		t.Fatal("the link still works after the phone stopped")
	}
	if mic.frames != 3 {
		t.Fatalf("played %d frames, want 3", mic.frames)
	}
}

func TestMicLinkEndsWhenThePhoneDoesNotReturn(t *testing.T) {
	l := testListener(t)
	mic := serveTestMic(t.Context(), l, 300*time.Millisecond, nil)
	_, raw, err := testPhone(l, "127.0.0.1", l.pair.Token)
	if err != nil {
		t.Fatal(err)
	}
	mic.expect(t, Live)
	raw.Close()
	mic.expect(t, Reconnecting)
	if err := mic.finish(t); err != nil {
		t.Fatal(err)
	}

	unused := testListener(t)
	_ = unused.socket.SetDeadline(time.Now().Add(100 * time.Millisecond))
	var timeout net.Error
	if err := serveTestMic(t.Context(), unused, time.Second, nil).finish(t); !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("an unused link ended with %v", err)
	}
}

// expectGoodbye checks that the app learns that the PC ended the microphone.
func expectGoodbye(t *testing.T, conn net.Conn) {
	t.Helper()
	answer := []byte{9}
	if _, err := io.ReadFull(conn, answer); err != nil || answer[0] != 0 {
		t.Fatalf("goodbye = %v, %v", answer, err)
	}
}

func TestMicStopsForThePCAndForAudioProblems(t *testing.T) {
	broken := errors.New("audio output stalled")
	l := testListener(t)
	mic := serveTestMic(t.Context(), l, time.Second, broken)
	conn, _, err := testPhone(l, "127.0.0.1", l.pair.Token)
	if err != nil {
		t.Fatal(err)
	}
	mic.expect(t, Live)
	if _, err := conn.Write(make([]byte, FrameSize)); err != nil {
		t.Fatal(err)
	}
	if err := mic.finish(t); err != broken {
		t.Fatalf("audio failure = %v", err)
	}
	expectGoodbye(t, conn)

	ctx, cancel := context.WithCancel(t.Context())
	l = testListener(t)
	mic = serveTestMic(ctx, l, time.Minute, nil)
	if conn, _, err = testPhone(l, "127.0.0.1", l.pair.Token); err != nil {
		t.Fatal(err)
	}
	mic.expect(t, Live)
	cancel()
	if err := mic.finish(t); err == nil {
		t.Fatal("stopping on the PC was reported as the phone's choice")
	}
	expectGoodbye(t, conn)

	ctx, cancel = context.WithCancel(t.Context())
	l = testListener(t)
	mic = serveTestMic(ctx, l, time.Minute, nil)
	_, raw, err := testPhone(l, "127.0.0.1", l.pair.Token)
	if err != nil {
		t.Fatal(err)
	}
	mic.expect(t, Live)
	raw.Close()
	mic.expect(t, Reconnecting)
	cancel()
	if err := mic.finish(t); err == nil {
		t.Fatal("stopping on the PC was reported as the phone's choice")
	}
}

func TestMicDropsOldSoundInsteadOfFallingBehind(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	const sent = 120
	played := make(chan byte, sent)
	gate := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- Receive(server, func(frame []byte) error {
			<-gate // The audio device is busy while a burst arrives.
			played <- frame[0]
			return nil
		})
	}()
	frame := make([]byte, FrameSize)
	for i := range sent {
		frame[0] = byte(i)
		if _, err := client.Write(frame); err != nil {
			t.Fatal(err)
		}
	}
	close(gate)
	client.Close()
	if err := <-done; !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	close(played)
	var got []byte
	for value := range played {
		got = append(got, value)
	}
	if len(got) > maxQueued+2 || got[len(got)-1] != sent-1 {
		t.Fatalf("played %d frames ending with %d", len(got), got[len(got)-1])
	}
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatal("frames were played out of order", got)
		}
	}
}
