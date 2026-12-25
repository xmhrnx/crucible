package remote

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"crucible/internal/settings"
)

func TestChatDiscoveryAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"llama:3b"},{"id":"llama:3b"},{"id":"other"}]}`)
		case "/v1/chat/completions":
			body, _ := io.ReadAll(r.Body)
			switch {
			case strings.Contains(string(body), "denied"):
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, `{"error":{"message":"test-key denied"}}`)
			case strings.Contains(string(body), "nothing"):
				io.WriteString(w, `{"choices":[]}`)
			default:
				io.WriteString(w, `{"choices":[{"message":{"content":"<think>draft</think> final prompt "}}]}`)
			}
		default:
			t.Error("unexpected request")
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := Connect(t.Context(), "Local", settings.Remote{Provider: Chat, URL: srv.URL + "/v1"}, "test-key", "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if len(c.Models) != 2 {
		t.Fatalf("discovery %d", len(c.Models))
	}
	m := c.Models[0]
	if got, err := m.Enhance(t.Context(), "bright", ""); err != nil || got != "final prompt" {
		t.Fatalf("got %q %v", got, err)
	}
	for _, prompt := range []string{" ", "nothing", "denied"} {
		if _, err := m.Enhance(t.Context(), prompt, ""); err == nil || strings.Contains(err.Error(), "test-key") {
			t.Fatalf("unexpected error %v", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.Enhance(ctx, "bright", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := newClient(settings.Remote{Provider: Chat, URL: "http://api.example.org/v1"}); err == nil {
		t.Fatal("plaintext public chat URL")
	}
}
