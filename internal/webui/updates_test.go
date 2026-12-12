package webui

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCancelledBrowserRequestDoesNotQueueWork(t *testing.T) {
	var pending func()
	s := New(&fakeHost{}, func(fn func()) { pending = fn }, t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	ran := false
	err := s.call(ctx, func() error { ran = true; return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("call: %v", err)
	}
	if pending != nil {
		pending()
	}
	if ran {
		t.Fatal("cancelled request still ran on UI thread")
	}
}

func TestStreamEndsAfterLogout(t *testing.T) {
	ts, s, _ := newTest(t, "password")
	c := client(t)
	c.Timeout = 5 * time.Second
	do(t, c, http.MethodPost, ts.URL+"/api/login", map[string]string{"password": "password"})
	resp, err := c.Get(ts.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	if first, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(first, "data: ") {
		t.Fatalf("first event: %q %v", first, err)
	}
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	do(t, c, http.MethodPost, ts.URL+"/api/logout", nil)
	s.hub.broadcast([]byte("{}"))
	if data, err := reader.ReadString('\n'); err != io.EOF || data != "" {
		t.Fatalf("stream after logout: %q %v", data, err)
	}
}

func TestVideoPlayback(t *testing.T) {
	ts, s, _ := newTest(t, "")
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	url := s.files.URL(path)
	if !strings.HasSuffix(url, ".mp4") || strings.Contains(url, "clip.mp4") {
		t.Fatalf("video URL: %q", url)
	}
	c := client(t)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=3-7")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusPartialContent || resp.Header.Get("Content-Type") != "video/mp4" || string(data) != "34567" {
		t.Fatalf("video range: %d %q %v", resp.StatusCode, data, err)
	}
	if resp, _ := do(t, c, http.MethodPost, ts.URL+"/api/outputs/"+idOf(url)+"/input", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("video as input image: got %d, want 400", resp.StatusCode)
	}
}

func TestSpilledImageUpload(t *testing.T) {
	ts, s, h := newTest(t, "")
	image, err := os.ReadFile(h.output)
	if err != nil {
		t.Fatal(err)
	}
	// Force the multipart reader to spill this file to disk.
	image = append(image, make([]byte, 1<<20)...)
	resp, item := upload(t, client(t), ts.URL, image)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload: %d %v", resp.StatusCode, item)
	}
	id, _ := item["id"].(string)
	path, ok := s.uploads.path(id)
	if !ok {
		t.Fatalf("unknown upload %q", id)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(saved, image) {
		t.Fatalf("stored %d of %d bytes: %v", len(saved), len(image), err)
	}
}

func TestThumbnailQueueCancellation(t *testing.T) {
	cache := newThumbCache(10, 1<<20)
	for range cap(cache.sem) {
		cache.sem <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := cache.make(ctx, "id", "unneeded.png", 64); !errors.Is(err, context.Canceled) {
		t.Fatalf("queued thumbnail: %v", err)
	}
}
