package settings

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/settings"
	"crucible/internal/ui/store"
	"crucible/internal/webui"
)

func TestWebHTTPSSetting(t *testing.T) {
	dir := t.TempDir()
	cfg, err := settings.LoadMobile(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := newWebHTTPS(&store.Store{Settings: cfg, Toasts: giode.Toaster()})
	if h.enabled.Checked() {
		t.Fatal("HTTPS should be opt-in")
	}
	for _, on := range []bool{true, false} {
		h.enabled.Toggle()
		saved, err := settings.LoadMobile(dir)
		if err != nil || saved.Web.HTTPS != on || cfg.Web.HTTPS != on || saved.Web.Enabled {
			t.Fatalf("HTTPS=%v was not saved independently: %v", on, err)
		}
	}
}

func TestWebLinksRefreshOnProtocolChange(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := webui.Config{Port: ln.Addr().(*net.TCPAddr).Port, TLSDir: t.TempDir()}
	ln.Close()
	s := webui.New(nil, nil, t.TempDir())
	defer s.Stop()
	var a webAddresses
	now := time.Now()
	for _, scheme := range []string{"http", "https", "http"} {
		cfg.HTTPS = scheme == "https"
		if err := s.Apply(cfg, true); err != nil {
			t.Fatal(err)
		}
		urls, local := a.urls(s, now)
		if !local || len(urls) != 1 || !strings.HasPrefix(urls[0], scheme+"://127.0.0.1:") {
			t.Fatalf("expected %s link immediately after switch, got %v", scheme, urls)
		}
	}
}
