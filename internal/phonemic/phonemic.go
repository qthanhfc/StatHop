// Package phonemic joins an explicitly paired phone to a local audio output.
package phonemic

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"time"
)

const (
	Rate = 16000
	// 20 ms of signed, little-endian, mono PCM.
	FrameSize = Rate / 50 * 2
	TokenSize = 32
)

type Pairing struct {
	Certificate tls.Certificate
	Token       [TokenSize]byte
	Fingerprint [sha256.Size]byte
	Expires     time.Time
}

func NewPairing() (Pairing, error) {
	var p Pairing
	now := time.Now()
	p.Expires = now.Add(5 * time.Minute)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return p, err
	}
	if _, err = rand.Read(p.Token[:]); err != nil {
		return p, err
	}
	// The phone trusts the fingerprint in the link, not the dates. The wide range
	// allows for a phone with a wrong clock. A name is required by strict parsers.
	cert := x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "StatHop Mic"}, NotBefore: now.Add(-48 * time.Hour), NotAfter: now.Add(48 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		return p, err
	}
	p.Certificate = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	p.Fingerprint = sha256.Sum256(der)
	return p, nil
}

func (p Pairing) Link(addr netip.AddrPort) string {
	return fmt.Sprintf("svmic://%s/%s/%s", addr, hex.EncodeToString(p.Fingerprint[:]), hex.EncodeToString(p.Token[:]))
}

// Accept completes the TLS handshake and checks the one phone's token.
func (p Pairing) Accept(raw net.Conn) (*tls.Conn, error) {
	conn := tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{p.Certificate}, MinVersion: tls.VersionTLS13})
	deadline := time.Now().Add(4 * time.Second)
	if p.Expires.Before(deadline) {
		deadline = p.Expires
	}
	_ = conn.SetDeadline(deadline)
	var token [TokenSize]byte
	if _, err := io.ReadFull(conn, token[:]); err != nil {
		return nil, err
	}
	if !time.Now().Before(p.Expires) || subtle.ConstantTimeCompare(token[:], p.Token[:]) != 1 {
		return nil, fmt.Errorf("mic pairing rejected")
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

// maxQueued bounds the delay after a slow network delivers late sound at once.
// Older frames are dropped down to resumeQueued, so a long call stays current.
const (
	maxQueued    = 15 // 300 ms
	resumeQueued = 3
)

// outputError marks a problem with the PC's audio device. Another connection
// from the phone cannot fix it.
type outputError struct{ error }

func (e outputError) Unwrap() error { return e.error }

// Receive plays frames until the phone stops, the connection drops or the audio
// device fails.
func Receive(conn net.Conn, write func([]byte) error) error {
	frames := make(chan [FrameSize]byte, maxQueued)
	failed := make(chan error, 1)
	broken := make(chan struct{})
	go func() {
		for frame := range frames {
			if err := write(frame[:]); err != nil {
				failed <- outputError{err}
				close(broken)
				// Let the reader finish even if it is adding a frame.
				for range frames {
				}
				return
			}
		}
		failed <- nil
	}()
	err := readFrames(conn, frames, broken)
	close(frames)
	if writeErr := <-failed; writeErr != nil {
		return writeErr
	}
	return err
}

func readFrames(conn net.Conn, frames chan [FrameSize]byte, broken <-chan struct{}) error {
	var frame [FrameSize]byte
	for {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := io.ReadFull(conn, frame[:]); err != nil {
			return err
		}
		if len(frames) == maxQueued {
			for len(frames) > resumeQueued {
				select {
				case <-frames:
				default:
				}
			}
		}
		select {
		case frames <- frame:
		case <-broken:
			return io.ErrClosedPipe
		}
	}
}
