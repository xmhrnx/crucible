package remote

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"crucible/internal/jobs"
)

// Signed CDN links are untrusted. Use a separate transport without the
// provider's key, cookies, custom trust roots, redirects or LAN access.
func fetchOutput(ctx context.Context, link string, r jobs.RemoteRequest, index int) (jobs.RemoteResult, error) {
	var result jobs.RemoteResult
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return result, errors.New("expected an HTTPS output link")
	}
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
		if err != nil {
			return nil, err
		}
		d := net.Dialer{Timeout: 10 * time.Second}
		for _, addr := range ips {
			if ip := addr.IP; ip.IsGlobalUnicast() && !ip.IsPrivate() {
				conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), "443"))
				if err == nil {
					return conn, nil
				}
			}
		}
		return nil, errors.New("output host unreachable")
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return result, errors.New("invalid output link")
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return result, errors.New("could not retrieve the provider's output")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, errors.New("provider output unavailable")
	}
	// Some providers use extensionless signed links.
	data := bufio.NewReader(resp.Body)
	header, err := data.Peek(12)
	if err != nil {
		return result, errors.New("truncated provider output")
	}
	return saveMedia(r, data, string(header[4:8]) == "ftyp", index)
}
