package receiver

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"stathop/internal/userdata"
)

// Only the server key is retained. Even someone who obtains the identity file
// cannot issue another certificate under the root installed on the phone.
type lanIdentity struct {
	Root, Leaf, ProtectedKey []byte
}

var identityMu sync.Mutex

func newLANIdentity(ip netip.Addr, now time.Time) (lanIdentity, error) {
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return lanIdentity{}, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return lanIdentity{}, err
	}
	serial := func() *big.Int {
		var b [16]byte
		rand.Read(b[:])
		b[0] |= 1
		return new(big.Int).SetBytes(b[:])
	}
	addr := net.IP(ip.AsSlice())
	root := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "StatHop " + ip.String() + " Local CA"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(365 * 24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true,
		KeyUsage: x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{"stathop.invalid"},
		PermittedIPRanges: []*net.IPNet{{IP: addr, Mask: net.CIDRMask(32, 32)}},
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &rootKey.PublicKey, rootKey)
	if err != nil {
		return lanIdentity{}, err
	}
	leaf := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "StatHop " + ip.String()},
		NotBefore: root.NotBefore, NotAfter: root.NotAfter, IPAddresses: []net.IP{addr},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, rootKey)
	if err != nil {
		return lanIdentity{}, err
	}
	key, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return lanIdentity{}, err
	}
	defer clear(key)
	protected, err := protectLANKey(key)
	return lanIdentity{rootDER, leafDER, protected}, err
}

func (id lanIdentity) certificate(ip netip.Addr, now time.Time) (tls.Certificate, error) {
	root, err := x509.ParseCertificate(id.Root)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(id.Leaf)
	if err != nil {
		return tls.Certificate{}, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	if _, err = leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: ip.String(), CurrentTime: now}); err != nil {
		return tls.Certificate{}, err
	}
	keyBytes, err := unprotectLANKey(id.ProtectedKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	defer clear(keyBytes)
	key, err := x509.ParseECPrivateKey(keyBytes)
	if err != nil {
		return tls.Certificate{}, err
	}
	if !key.PublicKey.Equal(leaf.PublicKey) {
		return tls.Certificate{}, errors.New("StatHop HTTPS key mismatch")
	}
	return tls.Certificate{Certificate: [][]byte{id.Leaf}, PrivateKey: key, Leaf: leaf}, nil
}

func loadLANIdentity(ip netip.Addr) (tls.Certificate, []byte, error) {
	identityMu.Lock()
	defer identityMu.Unlock()
	dir, err := userdata.Settings()
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	dir = filepath.Join(dir, "https")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return tls.Certificate{}, nil, err
	}
	path := filepath.Join(dir, ip.String()+".json")
	now := time.Now()
	var id lanIdentity
	data, err := os.ReadFile(path)
	replace := false
	switch {
	case err == nil:
		if err = json.Unmarshal(data, &id); err != nil {
			return tls.Certificate{}, nil, err
		}
		root, parseErr := x509.ParseCertificate(id.Root)
		if parseErr != nil {
			return tls.Certificate{}, nil, parseErr
		}
		if now.Before(root.NotAfter) {
			cert, err := id.certificate(ip, now)
			return cert, id.Root, err
		}
		replace = true
	case !errors.Is(err, os.ErrNotExist):
		return tls.Certificate{}, nil, err
	}
	id, err = newLANIdentity(ip, now)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	data, err = json.Marshal(id)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	staged, err := os.CreateTemp(dir, ".identity-*")
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	defer os.Remove(staged.Name())
	_, err = staged.Write(data)
	closeErr := staged.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	if replace {
		err = os.Rename(staged.Name(), path)
	} else {
		err = os.Link(staged.Name(), path)
		if errors.Is(err, os.ErrExist) {
			data, err = os.ReadFile(path)
			if err == nil {
				err = json.Unmarshal(data, &id)
			}
		}
	}
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	cert, err := id.certificate(ip, now)
	return cert, id.Root, err
}

// TrustCertificate returns only the public DER root, suitable for iOS and Android.
func (s *Server) TrustCertificate() []byte { return bytes.Clone(s.trustRoot) }
