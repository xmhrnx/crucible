package webui

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func testPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestWebHTTPS(t *testing.T) {
	dir := t.TempDir()
	h := &fakeHost{output: filepath.Join(dir, "out.png")}
	writePNG(t, h.output)
	s := New(h, func(fn func()) { go fn() }, dir)
	defer s.Stop()
	hash, err := HashPassword("secure test")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Port: testPort(t), TLSDir: filepath.Join(dir, "tls"), PasswordHash: hash}
	apply := func(https bool) string {
		t.Helper()
		cfg.HTTPS = https
		if err := s.Apply(cfg, true); err != nil {
			t.Fatal(err)
		}
		urls, local, err := s.Addresses()
		if err != nil || !local || len(urls) != 1 {
			t.Fatalf("addresses %v local=%v err=%v", urls, local, err)
		}
		return urls[0]
	}
	c := client(t)
	c.Timeout = 5 * time.Second
	login := func(base string) {
		t.Helper()
		res, _ := do(t, c, "POST", base+"/api/login", map[string]string{"password": "secure test"})
		if res.StatusCode != http.StatusOK || len(res.Cookies()) != 1 {
			t.Fatalf("sign-in failed: %d", res.StatusCode)
		}
		cookie := res.Cookies()[0]
		if cookie.Secure != cfg.HTTPS || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
			t.Fatal("unexpected session cookie flags")
		}
	}
	plain := apply(false)
	if plain != fmt.Sprintf("http://127.0.0.1:%d", cfg.Port) || s.Fingerprint() != "" || s.CertificatePEM() != "" {
		t.Fatalf("unexpected HTTP configuration: %s", plain)
	}
	login(plain)
	base := apply(true)
	if base != fmt.Sprintf("https://127.0.0.1:%d", cfg.Port) {
		t.Fatalf("HTTPS URL: %s", base)
	}
	public := s.CertificatePEM()
	block, rest := pem.Decode([]byte(public))
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 || strings.Contains(public, "PRIVATE KEY") {
		t.Fatal("export must contain just the public certificate")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(public)) {
		t.Fatal("missing public certificate")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true}
	defer tr.CloseIdleConnections()
	c.Transport = tr
	res, body := do(t, c, "GET", base+"/", nil)
	if res.TLS == nil || len(res.TLS.VerifiedChains) == 0 || !strings.Contains(string(body), `id="login-form"`) {
		t.Fatal("expected a trusted TLS connection requiring fresh sign-in")
	}
	leaf := res.TLS.PeerCertificates[0]
	if leaf.IsCA || fmt.Sprintf("% X", sha256.Sum256(leaf.Raw)) != s.Fingerprint() {
		t.Fatal("unexpected server certificate or fingerprint")
	}
	for _, name := range []string{"localhost", "127.0.0.1", "::1"} {
		if err := leaf.VerifyHostname(name); err != nil {
			t.Fatal(err)
		}
	}
	login(base)
	if res, _ := do(t, c, "GET", base+"/api/state", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("state: %d", res.StatusCode)
	}
	if res, data := do(t, c, "GET", base+s.files.URL(h.output)+"?download=1", nil); res.StatusCode != http.StatusOK || !strings.HasPrefix(string(data), "\x89PNG") || res.TLS == nil {
		t.Fatal("HTTPS output download failed")
	}
	if res, err := c.Get(plain + "/"); err == nil {
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("plaintext request accepted: %d", res.StatusCode)
		}
	}
	if res, _ := do(t, c, "POST", base+"/api/logout", nil); len(res.Cookies()) != 1 || !res.Cookies()[0].Secure || res.Cookies()[0].MaxAge >= 0 {
		t.Fatal("HTTPS sign-out did not clear the secure cookie")
	}
	if res, _ := do(t, c, "GET", base+"/api/state", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatal("logout failed")
	}
	apply(false)
	if res, _ := do(t, c, "GET", plain+"/api/state", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatal("old HTTP session survived protocol changes")
	}
	login(plain)
	s.Stop()
	base = apply(true)
	if public != s.CertificatePEM() {
		t.Fatal("certificate changed after restart")
	}
	if res, _ := do(t, c, "GET", base+"/", nil); res.StatusCode != http.StatusOK {
		t.Fatal("restarted HTTPS listener failed")
	}
}

func TestCertificateRenewal(t *testing.T) {
	dir := t.TempDir()
	c, err := openCertificate(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(c.path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("private key readable by other users")
	}
	saved := c.fingerprint
	c, err = openCertificate(dir, true)
	if err != nil || c.fingerprint != saved {
		t.Fatal("did not reuse identity")
	}
	for _, ip := range lanIPs() {
		if err := c.pair.Leaf.VerifyHostname(ip.String()); err != nil {
			t.Fatal(err)
		}
	}
	ip := net.ParseIP("192.168.234.12")
	if err := c.ensure(time.Now(), []net.IP{ip}); err != nil {
		t.Fatal(err)
	}
	if err := c.pair.Leaf.VerifyHostname(ip.String()); err != nil {
		t.Fatal(err)
	}
	saved = c.fingerprint
	if err := c.ensure(c.pair.Leaf.NotAfter.Add(-24*time.Hour), []net.IP{ip}); err != nil || c.fingerprint == saved {
		t.Fatalf("near-expiry renewal failed: %v", err)
	}
}

func TestHTTPSNeverFallsBackToHTTP(t *testing.T) {
	s := New(&fakeHost{}, func(fn func()) { go fn() }, t.TempDir())
	defer s.Stop()
	cfg := Config{Port: testPort(t)}
	if err := s.Apply(cfg, true); err != nil {
		t.Fatal(err)
	}
	if res, _ := do(t, client(t), "GET", fmt.Sprintf("http://127.0.0.1:%d/", cfg.Port), nil); res.StatusCode != http.StatusOK {
		t.Fatal("HTTP not running")
	}
	cfg.HTTPS = true
	cfg.TLSDir = filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(cfg.TLSDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(cfg, true); err == nil || s.Err() == nil || s.Running() {
		t.Fatal("HTTPS setup failure left a listener running")
	}
}
