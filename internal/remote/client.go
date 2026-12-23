// Package remote connects the native generation queue to another Crucible
// installation or to a compatible hosted image or video service.
package remote

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"crucible/internal/settings"
)

const (
	Crucible  = "crucible"
	Images    = "images"
	Videos    = "videos"
	Comfy     = "comfy"
	Replicate = "replicate"
	Fal       = "fal"
)

type Client struct {
	Name   string
	cfg    settings.Remote
	http   *http.Client
	key    string
	Models []*Model
}

func newClient(cfg settings.Remote) (*Client, error) {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("enter a server URL with http:// or https:// and no credentials or query")
	}
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	local := host == "localhost" || ip.IsLoopback()
	if u.Scheme == "http" && !local && !((cfg.Provider == Crucible || cfg.Provider == Comfy || cfg.Provider == Chat) && (ip.IsPrivate() || strings.HasSuffix(host, ".local"))) {
		return nil, errors.New("use HTTPS for cloud servers or enter a private LAN address for Crucible, ComfyUI or a text model")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = 4
	tr.ResponseHeaderTimeout = 10 * time.Minute
	if cfg.Certificate != "" {
		block, rest := pem.Decode([]byte(strings.TrimSpace(cfg.Certificate)))
		if u.Scheme != "https" || block == nil || block.Type != "CERTIFICATE" || len(rest) > 0 {
			return nil, errors.New("paste the public PEM certificate from Web access for an HTTPS server")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || cert.IsCA {
			return nil, errors.New("expected a public server certificate")
		}
		cfg.Certificate = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
		roots := x509.NewCertPool()
		roots.AddCert(cert)
		tr.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	jar, _ := cookiejar.New(nil)
	c := &Client{cfg: cfg, http: &http.Client{Transport: tr, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	return c, nil
}

// Connect validates the endpoint and authenticates without sending any
// prompts or starting a potentially billable generation.
func Connect(ctx context.Context, name string, cfg settings.Remote, secret, workflow string) (*Client, error) {
	c, err := newClient(cfg)
	if err != nil {
		return nil, err
	}
	c.Name = strings.TrimSpace(name)
	if c.Name == "" {
		// newClient has already validated the URL and rejected userinfo.
		u, _ := url.Parse(c.cfg.URL)
		c.Name = u.Host
	}
	switch cfg.Provider {
	case Crucible:
		err = c.discover(ctx, secret)
	case Comfy:
		c.key = strings.TrimSpace(secret)
		err = c.comfyModel(ctx, workflow)
	case Replicate, Fal:
		c.key = strings.TrimSpace(secret)
		err = c.hostedModels(ctx)
	case Chat:
		c.key = strings.TrimSpace(secret)
		err = c.chatModels(ctx)
	case Images, Videos:
		c.key = strings.TrimSpace(secret)
		err = c.cloudModels(ctx)
	default:
		err = errors.New("choose a remote provider")
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) Config() settings.Remote { return c.cfg }
func (c *Client) Close() {
	if c.cfg.Provider == Crucible {
		if u, err := url.Parse(c.cfg.URL); err == nil && len(c.http.Jar.Cookies(u)) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = c.json(ctx, "/api/logout", struct{}{}, nil)
		}
	}
	c.http.CloseIdleConnections()
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, contentType string, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.URL+path, body)
	if err != nil {
		return nil, err
	}
	if c.cfg.Provider == Crucible {
		req.Header.Set("X-Crucible", "1")
	} else if c.key != "" {
		switch {
		case c.cfg.Provider == Comfy && req.URL.Hostname() == "cloud.comfy.org":
			req.Header.Set("X-API-Key", c.key)
		case c.cfg.Provider == Fal:
			req.Header.Set("Authorization", "Key "+c.key)
		default:
			req.Header.Set("Authorization", "Bearer "+c.key)
		}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if size > 0 {
		req.ContentLength = size
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var unknown x509.UnknownAuthorityError
		if errors.As(err, &unknown) {
			return nil, errors.New("untrusted certificate. Paste the public certificate from the host’s Web access settings")
		}
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		var reply struct{ Error json.RawMessage }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&reply)
		var msg string
		if json.Unmarshal(reply.Error, &msg) != nil {
			var detail struct{ Message string }
			_ = json.Unmarshal(reply.Error, &detail)
			msg = detail.Message
		}
		if msg == "" {
			msg = resp.Status
		}
		if c.key != "" {
			msg = strings.ReplaceAll(msg, c.key, "[redacted]")
		}
		return nil, &httpError{resp.StatusCode, msg}
	}
	return resp, nil
}

type httpError struct {
	code    int
	message string
}

func (e *httpError) Error() string { return fmt.Sprintf("remote server (%d) %s", e.code, e.message) }

func decode(resp *http.Response, out any) error {
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out); err != nil {
		return fmt.Errorf("invalid response from the remote server: %w", err)
	}
	return nil
}

func (c *Client) json(ctx context.Context, path string, in, out any) error {
	method := "GET"
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
		method = "POST"
	}
	resp, err := c.do(ctx, method, path, body, "application/json", 0)
	if err != nil {
		return err
	}
	return decode(resp, out)
}

// Stream a single file between the multipart headers and final boundary.
func (c *Client) multipart(ctx context.Context, path string, fields map[string]string, field, file string, out any) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return err
		}
	}
	var src io.Reader
	var size int64
	if file != "" {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return errors.New("select a file for the remote input, not a folder")
		}
		if c.cfg.Provider == Crucible && st.Size() > 64<<20 {
			return errors.New("Crucible accepts remote inputs up to 64 MiB each")
		}
		size = st.Size()
		src = f
		h := textproto.MIMEHeader{}
		ext := strings.ToLower(filepath.Ext(file))
		h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": "input" + ext}))
		kind := mime.TypeByExtension(ext)
		if kind == "" {
			kind = "application/octet-stream"
		}
		h.Set("Content-Type", kind)
		if _, err = w.CreatePart(h); err != nil {
			return err
		}
	}
	n := buf.Len()
	if err := w.Close(); err != nil {
		return err
	}
	data := buf.Bytes()
	var body io.Reader = bytes.NewReader(data)
	if src != nil {
		body = io.MultiReader(bytes.NewReader(data[:n]), src, bytes.NewReader(data[n:]))
	}
	resp, err := c.do(ctx, "POST", path, body, w.FormDataContentType(), size+int64(len(data)))
	if err != nil {
		return err
	}
	return decode(resp, out)
}
