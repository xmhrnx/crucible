package webui

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// webCertificate owns a single self-signed server identity. Only the
// public certificate and fingerprint may leave the desktop.
type webCertificate struct {
	mu          sync.Mutex
	path        string
	lan         bool
	pair        *tls.Certificate
	fingerprint string
}

func openCertificate(dir string, lan bool) (*webCertificate, error) {
	if dir == "" {
		return nil, errors.New("missing certificate directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	c := &webCertificate{path: filepath.Join(dir, "identity.pem"), lan: lan}
	data, err := os.ReadFile(c.path)
	if err == nil {
		// Replace a damaged or mismatched pair, but never mask an I/O error.
		if pair, err := parseIdentity(data); err == nil {
			c.set(pair)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var ips []net.IP
	if lan {
		ips = lanIPs()
	}
	if err := c.ensure(time.Now(), ips); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *webCertificate) set(pair *tls.Certificate) {
	c.pair = pair
	c.fingerprint = fmt.Sprintf("% X", sha256.Sum256(pair.Certificate[0]))
}

// get runs for each new TLS connection. If DHCP has changed the address
// since startup, cover the actual local interface, never a client-supplied
// server name. Existing connections can finish with their original pair.
func (c *webCertificate) get(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var ips []net.IP
	if addr, ok := hello.Conn.LocalAddr().(*net.TCPAddr); ok && c.lan && addr.IP.IsPrivate() {
		ips = []net.IP{addr.IP}
	}
	if err := c.ensure(time.Now(), ips); err != nil {
		return nil, err
	}
	return c.pair, nil
}

// ensure runs at startup or under c.mu. Keep the same certificate across
// launches, including when the port changes, until renewal is necessary.
func (c *webCertificate) ensure(now time.Time, ips []net.IP) error {
	if c.pair != nil && validFor(c.pair.Leaf, now, ips) {
		return nil
	}
	addrs := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	if c.lan {
		addrs = append(addrs, lanIPs()...)
		for _, ip := range ips {
			if !containsIP(addrs, ip) {
				addrs = append(addrs, ip)
			}
		}
	}
	pair, data, err := createCertificate(now, addrs)
	if err != nil {
		return err
	}
	if err := saveIdentity(c.path, data); err != nil {
		return err
	}
	c.set(pair)
	return nil
}

func containsIP(addrs []net.IP, ip net.IP) bool {
	for _, addr := range addrs {
		if ip.Equal(addr) {
			return true
		}
	}
	return false
}

func validFor(leaf *x509.Certificate, now time.Time, ips []net.IP) bool {
	if leaf == nil || now.Before(leaf.NotBefore) || !now.Add(7*24*time.Hour).Before(leaf.NotAfter) {
		return false
	}
	for _, ip := range ips {
		if !containsIP(leaf.IPAddresses, ip) {
			return false
		}
	}
	return true
}

func validHost(host string) bool {
	if host == "" || strings.EqualFold(host, "localhost") || net.ParseIP(host) != nil {
		return false
	}
	for _, r := range host {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func createCertificate(now time.Time, ips []net.IP) (*tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	names := []string{"localhost"}
	// Some systems allow Unicode computer names, but DNS subject
	// alternative names must be ASCII. Local IP access must still work.
	if host, err := os.Hostname(); err == nil && validHost(host) {
		names = append(names, host)
		if !strings.Contains(host, ".") {
			names = append(names, host+".local")
		}
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "Crucible"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		DNSNames:              names,
		IPAddresses:           ips,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	priv, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv})...)
	pair, err := parseIdentity(data)
	return pair, data, err
}

func parseIdentity(data []byte) (*tls.Certificate, error) {
	pair, err := tls.X509KeyPair(data, data)
	if err != nil {
		return nil, err
	}
	if pair.Leaf == nil { // GODEBUG=x509keypairleaf=0
		pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0])
	}
	return &pair, err
}

// Keep certificate and key in one atomic replacement. CreateTemp uses
// owner-only permissions and never follows a pre-existing file symlink.
func saveIdentity(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".identity-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Fingerprint is the SHA-256 digest of the active HTTPS certificate,
// or the empty string when HTTPS is off.
func (s *Server) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cert == nil {
		return ""
	}
	s.cert.mu.Lock()
	defer s.cert.mu.Unlock()
	return s.cert.fingerprint
}

// CertificatePEM returns just the public certificate for the clipboard.
func (s *Server) CertificatePEM() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cert == nil {
		return ""
	}
	s.cert.mu.Lock()
	defer s.cert.mu.Unlock()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.cert.pair.Certificate[0]}))
}
