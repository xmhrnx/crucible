package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fileServer serves data with ranges and Hugging Face's checksum header;
// failEvery > 0 cuts every response after that many bytes once per range.
type fileServer struct {
	data     []byte
	sha      string
	served   atomic.Int64
	cutAfter int
	cut      sync.Map
	status   int
}

func (s *fileServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.status != 0 {
		w.WriteHeader(s.status)
		return
	}
	w.Header().Set("X-Linked-Etag", `"`+s.sha+`"`)
	start, end := 0, len(s.data)
	if rng := r.Header.Get("Range"); rng != "" {
		fmt.Sscanf(rng, "bytes=%d-%d", &start, &end)
		end++
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end-1, len(s.data)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start))
		w.WriteHeader(http.StatusPartialContent)
	}
	body := s.data[start:end]
	if s.cutAfter > 0 && len(body) > s.cutAfter {
		if _, done := s.cut.LoadOrStore(start, true); !done {
			body = body[:s.cutAfter] // a dropped connection
		}
	}
	n, _ := w.Write(body)
	s.served.Add(int64(n))
}

func newServer(t *testing.T, size int) (*fileServer, *httptest.Server) {
	data := make([]byte, size)
	rand.New(rand.NewSource(1)).Read(data)
	sum := sha256.Sum256(data)
	fs := &fileServer{data: data, sha: hex.EncodeToString(sum[:])}
	srv := httptest.NewServer(fs)
	t.Cleanup(srv.Close)
	return fs, srv
}

func init() {
	minSplit = 1 << 20
	firstWait = 10 * time.Millisecond
}

type syncPost struct{ mu sync.Mutex }

func (p *syncPost) post(f func()) { p.mu.Lock(); f(); p.mu.Unlock() }

func waitFor(t *testing.T, p *syncPost, task *Task, states ...State) State {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		st := task.State
		p.mu.Unlock()
		if slices.Contains(states, st) {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task stuck in %v (%v)", task.State, task.Err)
	return 0
}

func TestRangedWithDroppedConnections(t *testing.T) {
	fs, srv := newServer(t, 5<<20+123)
	fs.cutAfter = 300 << 10
	p := &syncPost{}
	m := NewManager(p.post)
	m.Connections = 4
	dest := filepath.Join(t.TempDir(), "sub", "model.gguf")
	p.mu.Lock()
	m.Add(Item{URL: srv.URL + "/model.gguf", Dest: dest})
	task := m.Tasks[0]
	p.mu.Unlock()
	if st := waitFor(t, p, task, Done, Failed); st != Done {
		t.Fatalf("failed: %v", task.Err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, fs.data) {
		t.Fatal("content differs")
	}
	if _, err := os.Stat(dest + ".part.json"); !os.IsNotExist(err) {
		t.Fatal("state file left behind")
	}
}

func TestResumeAfterRestart(t *testing.T) {
	fs, srv := newServer(t, 4<<20)
	dest := filepath.Join(t.TempDir(), "m.bin")
	f := func() *fetcher {
		var d, tot atomic.Int64
		var v atomic.Bool
		return &fetcher{client: http.DefaultClient, connections: 2, item: Item{URL: srv.URL, Dest: dest}, done: &d, total: &tot, verifying: &v}
	}
	// The first run stops partway, as when the app quits.
	ctx, cancel := context.WithCancel(context.Background())
	first := f()
	go func() {
		for first.done.Load() < 1<<20 {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	if err := first.run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("first run: %v", err)
	}
	before := fs.served.Load()
	if err := f().run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if again := fs.served.Load() - before; again >= int64(len(fs.data)) {
		t.Fatalf("resume fetched %d of %d bytes again", again, len(fs.data))
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, fs.data) {
		t.Fatal("content differs after resume")
	}
}

func TestChecksumMismatch(t *testing.T) {
	_, srv := newServer(t, 2<<20)
	p := &syncPost{}
	m := NewManager(p.post)
	dest := filepath.Join(t.TempDir(), "x.bin")
	p.mu.Lock()
	m.Add(Item{URL: srv.URL, Dest: dest, SHA256: strings.Repeat("0", 64)})
	task := m.Tasks[0]
	p.mu.Unlock()
	waitFor(t, p, task, Failed, Done)
	if !errors.Is(task.Err, ErrChecksum) {
		t.Fatalf("err = %v", task.Err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("corrupt part kept")
	}
}

func TestGatedIsPermanent(t *testing.T) {
	fs, srv := newServer(t, 10)
	fs.status = http.StatusUnauthorized
	var calls atomic.Int32
	f := &fetcher{client: http.DefaultClient, item: Item{URL: srv.URL, Dest: filepath.Join(t.TempDir(), "x")},
		auth: func(string) string { calls.Add(1); return "" },
		done: new(atomic.Int64), total: new(atomic.Int64), verifying: new(atomic.Bool)}
	err := f.run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "401") || calls.Load() != 1 {
		t.Fatalf("err = %v after %d calls", err, calls.Load())
	}
}

// Retrying right after a cancel waits for the canceled run to end, so it
// can't stop the new one or write to the same partial file.
func TestRetryRightAfterCancel(t *testing.T) {
	fs, _ := newServer(t, 2<<20)
	var hold atomic.Bool
	hold.Store(true)
	started := make(chan struct{}, 16)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hold.Load() {
			started <- struct{}{}
			<-r.Context().Done()
			return
		}
		fs.ServeHTTP(w, r)
	}))
	t.Cleanup(slow.Close)
	p := &syncPost{}
	m := NewManager(p.post)
	dest := filepath.Join(t.TempDir(), "x.bin")
	p.mu.Lock()
	m.Add(Item{URL: slow.URL, Dest: dest})
	task := m.Tasks[0]
	p.mu.Unlock()
	<-started
	p.mu.Lock()
	m.Cancel(task)
	hold.Store(false)
	m.Retry(task)
	p.mu.Unlock()
	if st := waitFor(t, p, task, Done, Paused, Failed, Canceled); st != Done {
		t.Fatalf("retried download ended %v", st)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, fs.data) {
		t.Fatalf("content differs (%v)", err)
	}
}
