package phonemic

import (
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"testing"
)

func TestPhoneMicStream(t *testing.T) {
	for _, valid := range []bool{false, true} {
		p, err := NewPairing()
		if err != nil {
			t.Fatal(err)
		}
		server, client := net.Pipe()
		done := make(chan error, 1)
		go func() {
			defer server.Close()
			conn, err := p.Accept(server)
			if err != nil {
				done <- err
				return
			}
			done <- Receive(conn, func(b []byte) error {
				if len(b) != FrameSize || b[0] != 56 {
					return errors.New("bad PCM")
				}
				return io.EOF
			})
		}()
		c := tls.Client(client, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) != 1 || sha256.Sum256(s.PeerCertificates[0].Raw) != p.Fingerprint {
				return errors.New("PC fingerprint mismatch")
			}
			return nil
		}})
		token := p.Token
		if !valid {
			token[0] ^= 1
		}
		if _, err = c.Write(token[:]); err != nil {
			t.Fatal(err)
		}
		var answer [1]byte
		_, err = io.ReadFull(c, answer[:])
		if valid {
			if err != nil || answer[0] != 1 {
				t.Fatal(err, answer)
			}
			frame := make([]byte, FrameSize)
			frame[0] = 56
			if _, err = c.Write(frame); err != nil {
				t.Fatal(err)
			}
			if err = <-done; !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
		} else {
			if err == nil {
				t.Fatal("invalid token accepted")
			}
			if err = <-done; err == nil || err == io.EOF {
				t.Fatal(err)
			}
		}
		_ = client.Close()
	}
}
