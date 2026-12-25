package remote

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"crucible/internal/settings"
)

func testIdentity(t *testing.T, ip string, expiry time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: expiry, IPAddresses: []net.IP{net.ParseIP(ip)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}
}

func TestChatServerVerification(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.Method == http.MethodHead {
			if r.Header.Get("Authorization") != "" {
				t.Error("probe sent a key")
			}
			http.Error(w, "no directory", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Authorization") != "Bearer saved-key" {
			t.Error("missing key")
		}
		fmt.Fprint(w, `{"data":[{"id":"writer"}]}`)
	}))
	identity := testIdentity(t, "127.0.0.1", time.Now().Add(time.Hour))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{identity}}
	srv.StartTLS()
	defer srv.Close()
	for _, models := range []string{"", "writer"} {
		requests.Store(0)
		cfg := settings.Remote{URL: srv.URL + "/v1", Provider: Chat, Models: models}
		_, err := Connect(t.Context(), "Local", cfg, "saved-key", "")
		var review *CertificateReview
		if !errors.As(err, &review) || review.Fingerprint != fmt.Sprintf("% X", sha256.Sum256(identity.Certificate[0])) || requests.Load() != 0 {
			t.Fatalf("unexpected handshake: %v, %d requests", err, requests.Load())
		}
		cfg.Certificate = review.Certificate
		client, err := Connect(t.Context(), "Local", cfg, "saved-key", "")
		if err != nil {
			t.Fatal(err)
		}
		client.Close()
		if requests.Load() != 1 || len(client.Models) != 1 {
			t.Fatal("expected one connection after approval")
		}
		old := testIdentity(t, "127.0.0.1", time.Now().Add(time.Hour))
		cfg.Certificate = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: old.Certificate[0]}))
		_, err = Connect(t.Context(), "Local", cfg, "saved-key", "")
		if !errors.As(err, &review) || review.Server != cfg || requests.Load() != 1 {
			t.Fatalf("stale pin: %v", err)
		}
	}
}

func TestIneligibleServerCertificates(t *testing.T) {
	future := time.Now().Add(time.Hour)
	valid := testIdentity(t, "127.0.0.1", future)
	for _, tc := range []struct {
		provider, address string
		pair              tls.Certificate
	}{
		{Images, "https://127.0.0.1", valid},
		{Chat, "https://api.example.org", valid},
		{Chat, "https://127.0.0.1", testIdentity(t, "127.0.0.2", future)},
		{Crucible, "https://127.0.0.1", testIdentity(t, "127.0.0.1", time.Now().Add(-time.Minute))},
	} {
		leaf, err := x509.ParseCertificate(tc.pair.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		err = serverError(settings.Remote{Provider: tc.provider, URL: tc.address}, &tls.CertificateVerificationError{UnverifiedCertificates: []*x509.Certificate{leaf}, Err: x509.UnknownAuthorityError{Cert: leaf}})
		var review *CertificateReview
		if err == nil || errors.As(err, &review) || strings.Contains(err.Error(), "Web access") || strings.Contains(err.Error(), "Paste") {
			t.Errorf("%s %s: %v", tc.provider, tc.address, err)
		}
	}
}

func TestPlaintextWarning(t *testing.T) {
	for address, want := range map[string]bool{"http://127.0.0.1:11434/v1": false, "http://localhost": false, "http://[::1]:1234": false, "http://192.168.1.2:1234": true, "https://192.168.1.2:7880": false, "http://pc.local": true} {
		if InsecureNetworkURL(address) != want {
			t.Error(address)
		}
	}
}

func TestTrustedHTTPSChatWithoutSavedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer api-key" {
			t.Errorf("unexpected request to %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[{"id":"writer"}]}`)
	}))
	defer srv.Close()
	c, err := newClient(settings.Remote{Provider: Chat, URL: srv.URL + "/v1"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// The test transport trusts the test server just as the device trust
	// store would trust a hosted provider.
	c.http.Transport = srv.Client().Transport
	c.key = "api-key"
	if err := c.chatModels(t.Context()); err != nil || len(c.Models) != 1 || c.Config().Certificate != "" {
		t.Fatalf("trusted enhancer discovery failed: %v", err)
	}
}
