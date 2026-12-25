package webui

import (
	"context"
	"net/http"
	"testing"
)

// Without a password, a web page whose domain is re-pointed at this
// computer (DNS rebinding) must not reach the server.
func TestRebindingIsRefusedWithoutPassword(t *testing.T) {
	get := func(t *testing.T, url, host string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	open, _, _ := newTest(t, "")
	for host, want := range map[string]int{
		"127.0.0.1:7880": http.StatusOK, "192.168.1.20:7880": http.StatusOK, "[::1]:7880": http.StatusOK, "[fe80::1]": http.StatusOK,
		"localhost:7880": http.StatusOK, "studio": http.StatusOK, "Studio.local:7880": http.StatusOK, "studio.lan": http.StatusOK,
		"attacker.example:7880": http.StatusForbidden, "local.attacker.example": http.StatusForbidden,
		"127.0.0.1.attacker.example": http.StatusForbidden, "attacker.example.": http.StatusForbidden,
	} {
		if got := get(t, open.URL+"/api/state", host); got != want {
			t.Errorf("host %q answered %d, want %d", host, got, want)
		}
	}
	// A password already stops these pages: they have no session cookie.
	locked, _, _ := newTest(t, "hunter2")
	if got := get(t, locked.URL+"/", "crucible.example.org"); got != http.StatusOK {
		t.Errorf("sign-in page behind a domain answered %d", got)
	}
}
