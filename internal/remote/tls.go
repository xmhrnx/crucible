package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"crucible/internal/settings"
)

// CertificateReview is returned only after TLS rejected the handshake.
// The caller must verify the fingerprint before starting a new connection.
type CertificateReview struct {
	Server      settings.Remote
	Fingerprint string
	Certificate string
}

func (e *CertificateReview) Error() string {
	return "verify the server’s HTTPS fingerprint in Settings before connecting"
}

func loopback(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func privateHost(host string) bool {
	return loopback(host) || net.ParseIP(host).IsPrivate() || strings.HasSuffix(strings.ToLower(host), ".local")
}

// InsecureNetworkURL distinguishes plaintext network traffic from on-device
// requests to services like Ollama.
func InsecureNetworkURL(address string) bool {
	u, err := url.Parse(strings.TrimSpace(address))
	return err == nil && u.Scheme == "http" && u.Hostname() != "" && !loopback(u.Hostname())
}

func serverError(cfg settings.Remote, err error) error {
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); !ok {
		return err
	}
	untrusted := errors.New("untrusted HTTPS certificate. Check the server’s certificate chain or your device’s trusted authorities")
	u, parseErr := url.Parse(cfg.URL)
	if parseErr != nil || u.Scheme != "https" || u.Hostname() == "" {
		return untrusted
	}
	reviewable := cfg.Provider == Crucible || ((cfg.Provider == Comfy || cfg.Provider == Chat) && privateHost(u.Hostname()))
	if !reviewable {
		return untrusted
	}
	var verification *tls.CertificateVerificationError
	if !errors.As(err, &verification) || len(verification.UnverifiedCertificates) == 0 {
		return untrusted
	}
	// Only offer an exact self-signed server identity. Never accept a CA,
	// a broken chain, or a certificate issued for another machine.
	leaf := verification.UnverifiedCertificates[0]
	if leaf.IsCA || !bytes.Equal(leaf.RawIssuer, leaf.RawSubject) || leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil {
		return untrusted
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: u.Hostname(), Roots: roots}); err != nil {
		return err
	}
	return &CertificateReview{
		Server:      cfg,
		Fingerprint: fmt.Sprintf("% X", sha256.Sum256(leaf.Raw)),
		Certificate: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw})),
	}
}

// Explicit chat IDs bypass discovery. Check HTTPS before the first prompt
// without sending credentials or requiring the provider to implement /models.
func (c *Client) checkHTTPS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.cfg.URL+"/models", nil)
	if err != nil {
		return err
	}
	if req.URL.Scheme != "https" {
		return nil
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return serverError(c.cfg, err)
	}
	resp.Body.Close()
	return nil
}
