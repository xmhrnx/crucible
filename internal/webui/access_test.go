package webui

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWebAccessPasswordLifecycle(t *testing.T) {
	ts, s, host := newTest(t, "")
	c := client(t)
	c.Timeout = 4 * time.Second
	file := s.files.URL(host.output)
	checkPage := func(locked bool) {
		t.Helper()
		resp, data := do(t, c, "GET", ts.URL+"/", nil)
		page := string(data)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" ||
			strings.Contains(page, `id="login-form"`) != locked || strings.Contains(page, `id="gallery"`) == locked {
			t.Fatalf("wrong page for locked=%v: HTTP %d, %s", locked, resp.StatusCode, page)
		}
	}
	change := func(pw string) {
		t.Helper()
		hash, err := HashPassword(pw)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Get(ts.URL + "/api/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		reader := bufio.NewReader(resp.Body)
		if line, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(line, "data: ") {
			t.Fatalf("initial state: %q, %v", line, err)
		}
		if err := s.Apply(Config{PasswordHash: hash}, false); err != nil {
			t.Fatal(err)
		}
		if b, err := io.ReadAll(reader); err != nil || string(b) != "\n" {
			t.Fatalf("expected idle stream to close immediately: %q, %v", b, err)
		}
	}
	login := func(pw string) {
		t.Helper()
		resp, _ := do(t, c, "POST", ts.URL+"/api/login", map[string]string{"password": pw})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login returned %d", resp.StatusCode)
		}
	}
	checkPage(false)
	change(" shared passphrase ")
	checkPage(true)
	for _, path := range []string{"/login.js", "/app.css", "/icon.svg"} {
		if resp, _ := do(t, c, "GET", ts.URL+path, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("login asset %s returned %d", path, resp.StatusCode)
		}
	}
	for _, path := range []string{"/app.js", "/api/models/m1", "/api/jobs/j1", "/api/state", "/api/events", "/api/history", file, file + "?w=160", file + "?download=1"} {
		if resp, _ := do(t, c, "GET", ts.URL+path, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("unauthenticated GET %s returned %d", path, resp.StatusCode)
		}
	}
	for _, path := range []string{"/api/run", "/api/uploads", "/api/history/delete", "/api/history/inputs", "/api/jobs/j1/cancel"} {
		if resp, _ := do(t, c, "POST", ts.URL+path, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("unauthenticated POST %s returned %d", path, resp.StatusCode)
		}
	}
	login(" shared passphrase ")
	checkPage(false)
	if resp, _ := do(t, c, "GET", ts.URL+file, nil); resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		t.Fatal("protected output should be available only without caching")
	}
	change("replacement")
	checkPage(true)
	if resp, _ := do(t, c, "GET", ts.URL+file, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session still reads files: %d", resp.StatusCode)
	}
	login("replacement")
	checkPage(false)
	if err := s.Apply(Config{}, false); err != nil {
		t.Fatal(err)
	}
	c = client(t)
	checkPage(false)
}
