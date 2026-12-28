package receiver

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"

	"stathop/internal/userdata"
)

// The certificate and its key stay in their original files on the PC.
type SiteTLS struct {
	Host, ChainPath, KeyPath string
	Disabled                 bool `json:"disabled,omitempty"`
}

func (site SiteTLS) Enabled() bool { return site.Host != "" && !site.Disabled }

func siteTLSPath() (string, error) {
	root, err := userdata.Settings()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "https-site.json"), nil
}

func ReadSiteTLS() (SiteTLS, error) {
	path, err := siteTLSPath()
	if err != nil {
		return SiteTLS{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return SiteTLS{}, nil
	}
	if err != nil {
		return SiteTLS{}, err
	}
	var site SiteTLS
	err = json.Unmarshal(data, &site)
	if err == nil && site.Host == "" && !site.Disabled {
		err = errors.New("missing HTTPS hostname")
	}
	return site, err
}

func (site SiteTLS) Save() error {
	if !site.Disabled {
		if _, err := site.keyPair(nil); err != nil {
			return err
		}
	}
	path, err := siteTLSPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".https-site-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(site)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (site SiteTLS) keyPair(roots *x509.CertPool) (tls.Certificate, error) {
	if len(site.Host) > 253 || !strings.Contains(site.Host, ".") || net.ParseIP(site.Host) != nil || !filepath.IsAbs(site.ChainPath) || !filepath.IsAbs(site.KeyPath) {
		return tls.Certificate{}, errors.New("invalid HTTPS name or certificate path")
	}
	for _, label := range strings.Split(site.Host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return tls.Certificate{}, errors.New("invalid DNS name")
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return tls.Certificate{}, errors.New("invalid DNS name")
			}
		}
	}
	pair, err := tls.LoadX509KeyPair(site.ChainPath, site.KeyPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return tls.Certificate{}, err
	}
	intermediates := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		intermediate, err := x509.ParseCertificate(der)
		if err != nil {
			return tls.Certificate{}, err
		}
		intermediates.AddCert(intermediate)
	}
	if _, err = leaf.Verify(x509.VerifyOptions{DNSName: site.Host, Roots: roots, Intermediates: intermediates}); err != nil {
		return tls.Certificate{}, err
	}
	pair.Leaf = leaf
	return pair, nil
}
