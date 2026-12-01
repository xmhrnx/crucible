package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Errors a retry won't fix.
var (
	ErrChecksum = errors.New("the file's checksum doesn't match")
	ErrNoSpace  = errors.New("not enough free disk space")
)

type permanentError struct{ error }

func (e permanentError) Unwrap() error { return e.error }

// fetcher downloads one file.
type fetcher struct {
	client      *http.Client
	auth        func(host string) string
	connections int
	item        Item
	done        *atomic.Int64 // bytes on disk, for progress
	total       *atomic.Int64
	verifying   *atomic.Bool
}

// partState is saved next to the .part file so a download resumes where
// it stopped, even after the app restarts.
type partState struct {
	URL      string    `json:"url"`
	Total    int64     `json:"total"`
	Segments []segment `json:"segments"`
}

type segment struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"` // exclusive
	Done  int64 `json:"done"`
}

// probe is what the server says about the file.
type probe struct {
	total   int64
	ranges  bool
	linkSHA string // Hugging Face's X-Linked-Etag: the LFS file's SHA-256
}

func (f *fetcher) request(ctx context.Context, rng string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.item.URL, nil)
	if err != nil {
		return nil, permanentError{err}
	}
	req.Header.Set("User-Agent", "crucible-downloader")
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	if f.auth != nil {
		if tok := f.auth(req.URL.Hostname()); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	return f.client.Do(req)
}

// statusError turns a bad response into an error, permanent when retrying
// won't help.
func statusError(resp *http.Response, host string) error {
	msg := fmt.Sprintf("%s answered %s", host, resp.Status)
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		if strings.HasSuffix(host, "huggingface.co") {
			msg += ": the model is gated or private; accept its license on huggingface.co and add a Hugging Face token in Settings → Downloads"
		}
		return permanentError{errors.New(msg)}
	case http.StatusNotFound, http.StatusGone:
		return permanentError{errors.New(msg + ": the file isn't there (moved or renamed?)")}
	case http.StatusTooManyRequests:
		return errors.New(msg + " (rate limited)")
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return permanentError{errors.New(msg)}
	}
	return errors.New(msg)
}

func (f *fetcher) probe(ctx context.Context) (probe, error) {
	var p probe
	resp, err := f.request(ctx, "bytes=0-0")
	if err != nil {
		return p, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	for r := resp; r != nil; r = r.Request.Response {
		if e := strings.Trim(r.Header.Get("X-Linked-Etag"), `"`); len(e) == 64 {
			p.linkSHA = strings.ToLower(e)
		}
	}
	switch resp.StatusCode {
	case http.StatusPartialContent:
		p.ranges = true
		if _, total, ok := strings.Cut(resp.Header.Get("Content-Range"), "/"); ok {
			p.total, _ = strconv.ParseInt(total, 10, 64)
		}
	case http.StatusOK:
		p.total = resp.ContentLength
	default:
		return p, statusError(resp, resp.Request.URL.Hostname())
	}
	return p, nil
}

func (f *fetcher) partPath() string  { return f.item.Dest + ".part" }
func (f *fetcher) statePath() string { return f.item.Dest + ".part.json" }

// run downloads the file into Dest.
func (f *fetcher) run(ctx context.Context) error {
	p, err := retry(ctx, func() (probe, error) { return f.probe(ctx) })
	if err != nil {
		return err
	}
	want := strings.ToLower(f.item.SHA256)
	if want == "" {
		want = p.linkSHA
	}
	if p.total <= 0 {
		p.total = f.item.Size
	}
	f.total.Store(p.total)
	if err := os.MkdirAll(filepath.Dir(f.item.Dest), 0o755); err != nil {
		return permanentError{err}
	}
	st := f.loadState(p)
	if err := f.checkSpace(st); err != nil {
		return err
	}
	if p.ranges && p.total > 0 {
		err = f.ranged(ctx, st)
	} else {
		err = f.single(ctx)
	}
	if err != nil {
		return err
	}
	if want != "" {
		f.verifying.Store(true)
		got, err := fileSHA256(ctx, f.partPath())
		if err != nil {
			return err
		}
		if got != want {
			os.Remove(f.partPath())
			os.Remove(f.statePath())
			return permanentError{fmt.Errorf("%w (expected %s…, got %s…); the partial file was deleted", ErrChecksum, want[:12], got[:12])}
		}
	}
	os.Remove(f.statePath())
	return os.Rename(f.partPath(), f.item.Dest)
}

// loadState resumes a saved download of the same file, or plans a new one.
func (f *fetcher) loadState(p probe) *partState {
	var st partState
	if b, err := os.ReadFile(f.statePath()); err == nil && json.Unmarshal(b, &st) == nil &&
		st.URL == f.item.URL && st.Total == p.total && p.ranges {
		if fi, err := os.Stat(f.partPath()); err == nil && fi.Size() == st.Total {
			var done int64
			for _, s := range st.Segments {
				done += s.Done
			}
			f.done.Store(done)
			return &st
		}
	}
	os.Remove(f.partPath())
	st = partState{URL: f.item.URL, Total: p.total}
	n := int64(f.connections)
	if n < 1 || p.total < minSplit {
		n = 1
	}
	chunk := p.total / n
	for i := int64(0); i < n; i++ {
		end := (i + 1) * chunk
		if i == n-1 {
			end = p.total
		}
		st.Segments = append(st.Segments, segment{Start: i * chunk, End: end})
	}
	return &st
}

func (f *fetcher) checkSpace(st *partState) error {
	need := st.Total
	for _, s := range st.Segments {
		need -= s.Done
	}
	free, err := freeSpace(filepath.Dir(f.item.Dest))
	if err != nil || need <= 0 {
		return nil
	}
	if free < need+256<<20 {
		return permanentError{fmt.Errorf("%w: %s needs %.1f GB more, %s has %.1f GB free",
			ErrNoSpace, filepath.Base(f.item.Dest), float64(need)/1e9, filepath.Dir(f.item.Dest), float64(free)/1e9)}
	}
	return nil
}

// ranged fetches the segments in parallel into a file of the full size.
func (f *fetcher) ranged(ctx context.Context, st *partState) error {
	out, err := os.OpenFile(f.partPath(), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return permanentError{err}
	}
	defer out.Close()
	if err := out.Truncate(st.Total); err != nil {
		return permanentError{err}
	}
	var mu sync.Mutex     // guards st's segments
	var saveMu sync.Mutex // one save at a time
	save := func() {
		saveMu.Lock()
		defer saveMu.Unlock()
		mu.Lock()
		b, _ := json.Marshal(st)
		mu.Unlock()
		// The snapshot only counts bytes already written; put them on disk
		// before the state says they're there.
		out.Sync()
		writeFileAtomic(f.statePath(), b)
	}
	save()
	stop := make(chan struct{})
	saverDone := make(chan struct{})
	go func() {
		defer close(saverDone)
		t := time.NewTicker(saveEvery)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				save()
			case <-stop:
				return
			}
		}
	}()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, len(st.Segments))
	for i := range st.Segments {
		go func(s *segment) {
			_, err := retry(ctx, func() (struct{}, error) {
				return struct{}{}, f.segment(ctx, out, s, &mu)
			})
			if err != nil {
				cancel() // one segment failing for good stops the others
			}
			errs <- err
		}(&st.Segments[i])
	}
	var first error
	for range st.Segments {
		if err := <-errs; err != nil && (first == nil || errors.Is(first, context.Canceled)) {
			first = err
		}
	}
	// A periodic save may be mid-write; let it finish so it can't overwrite
	// the final state or still be writing when the next run reads it.
	close(stop)
	<-saverDone
	save()
	return first
}

// writeFileAtomic replaces path with b so a reader sees the old or the new
// contents, never a truncated mix.
func writeFileAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if serr := tmp.Sync(); err == nil {
		err = serr
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

func (f *fetcher) segment(ctx context.Context, out *os.File, s *segment, mu *sync.Mutex) error {
	mu.Lock()
	from := s.Start + s.Done
	mu.Unlock()
	if from >= s.End {
		return nil
	}
	resp, err := f.request(ctx, fmt.Sprintf("bytes=%d-%d", from, s.End-1))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return statusError(resp, resp.Request.URL.Hostname())
	}
	buf := make([]byte, 1<<20)
	off := from
	for off < s.End {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if int64(n) > s.End-off {
				n = int(s.End - off)
			}
			if _, werr := out.WriteAt(buf[:n], off); werr != nil {
				return permanentError{werr}
			}
			off += int64(n)
			mu.Lock()
			s.Done = off - s.Start
			mu.Unlock()
			f.done.Add(int64(n))
		}
		if err == io.EOF {
			if off < s.End {
				return io.ErrUnexpectedEOF
			}
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// single fetches without ranges: from the start, in one stream.
func (f *fetcher) single(ctx context.Context) error {
	_, err := retry(ctx, func() (struct{}, error) {
		f.done.Store(0)
		resp, err := f.request(ctx, "")
		if err != nil {
			return struct{}{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return struct{}{}, statusError(resp, resp.Request.URL.Hostname())
		}
		out, err := os.Create(f.partPath())
		if err != nil {
			return struct{}{}, permanentError{err}
		}
		_, err = io.Copy(out, &counter{r: resp.Body, n: f.done})
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return struct{}{}, err
	})
	return err
}

type counter struct {
	r io.Reader
	n *atomic.Int64
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n.Add(int64(n))
	return n, err
}

// minSplit is the smallest file fetched over several connections.
var minSplit int64 = 64 << 20

// saveEvery is how often a ranged download's state is saved while it runs.
var saveEvery = 2 * time.Second

// firstWait is the first retry's delay; it doubles each time.
var firstWait = time.Second

// retry runs fn until it succeeds, fails for good, or the context ends:
// 6 attempts, waiting 1, 2, 4, 8 and 16 seconds between them.
func retry[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	var zero T
	wait := firstWait
	for attempt := 1; ; attempt++ {
		v, err := fn()
		if err == nil {
			return v, nil
		}
		var perm permanentError
		if errors.As(err, &perm) {
			return zero, perm.error
		}
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if attempt == 6 {
			return zero, err
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return zero, ctx.Err()
		}
		wait *= 2
	}
}

func fileSHA256(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 4<<20)
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// hostOf is a URL's host name.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
