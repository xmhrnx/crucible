package webui

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeHost serves one model and one output.
type fakeHost struct {
	mu     sync.Mutex
	output string
	runs   []RunRequest
}

func (h *fakeHost) State(f Files) State {
	return State{Models: []Model{{ID: "m1", Name: "Test"}}, Queue: []JobView{}, Recent: []JobView{
		{ID: "j1", Status: "done", Outputs: []string{f.URL(h.output)}},
	}}
}
func (h *fakeHost) Model(id string) (ModelDetail, error) {
	if id != "m1" {
		return ModelDetail{}, errors.New("no such model")
	}
	return ModelDetail{Model: Model{ID: "m1", Name: "Test"}, Fields: []Field{{ID: "prompt", Type: "text"}}}, nil
}
func (h *fakeHost) Preset(string, string) (map[string]json.RawMessage, error) { return nil, nil }
func (h *fakeHost) Run(req RunRequest) (RunResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.runs = append(h.runs, req)
	return RunResult{Jobs: []string{"j2"}}, nil
}
func (h *fakeHost) Cancel(string) error { return nil }
func (h *fakeHost) History(f Files, _ string, _, _ int) HistoryPage {
	url := f.URL(h.output)
	return HistoryPage{Items: []HistoryItem{{ID: idOf(url), Image: url}}, Total: 1}
}
func (h *fakeHost) ValidateOutputs(paths []string) error {
	if len(paths) != 1 || paths[0] != h.output {
		return errors.New("not in history")
	}
	return nil
}
func (h *fakeHost) DeleteOutputs(paths []string) error {
	if err := h.ValidateOutputs(paths); err != nil {
		return err
	}
	return os.Remove(paths[0])
}
func (h *fakeHost) Settings(string) (OutputSettings, error) { return OutputSettings{Model: "m1"}, nil }

func writePNG(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 8, 6))); err != nil {
		t.Fatal(err)
	}
}

// newTest starts a server on a test listener; post runs inline, as if on
// the UI goroutine.
func newTest(t *testing.T, password string) (*httptest.Server, *Server, *fakeHost) {
	t.Helper()
	dir := t.TempDir()
	host := &fakeHost{output: filepath.Join(dir, "out.png")}
	writePNG(t, host.output)
	s := New(host, func(fn func()) { go fn() }, filepath.Join(dir, "uploads"))
	if password != "" {
		hash, err := HashPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		s.auth.setAccess(hash, false)
	}
	ts := httptest.NewServer(s.routes())
	t.Cleanup(ts.Close)
	return ts, s, host
}

func client(t *testing.T) *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func do(t *testing.T, c *http.Client, method, url string, body any) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Crucible", "1")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestPasswordGuardsTheAPI(t *testing.T) {
	ts, _, _ := newTest(t, "hunter2")
	c := client(t)
	if resp, _ := do(t, c, "GET", ts.URL+"/api/state", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("state without signing in: %d", resp.StatusCode)
	}
	if resp, _ := do(t, c, "GET", ts.URL+"/", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("the page itself loads without signing in: %d", resp.StatusCode)
	}
	if resp, _ := do(t, c, "POST", ts.URL+"/api/login", map[string]string{"password": "nope"}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", resp.StatusCode)
	}
	if resp, _ := do(t, c, "POST", ts.URL+"/api/login", map[string]string{"password": "hunter2"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("right password: %d", resp.StatusCode)
	}
	resp, body := do(t, c, "GET", ts.URL+"/api/state", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"Test"`) {
		t.Fatalf("state after signing in: %d %s", resp.StatusCode, body)
	}
	do(t, c, "POST", ts.URL+"/api/logout", nil)
	if resp, _ := do(t, c, "GET", ts.URL+"/api/state", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("state after signing out: %d", resp.StatusCode)
	}
}

func TestChangesNeedTheHeader(t *testing.T) {
	ts, _, host := newTest(t, "")
	resp, err := http.Post(ts.URL+"/api/run", "application/json", strings.NewReader(`{"model":"m1"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || len(host.runs) != 0 {
		t.Fatalf("a cross-site style POST got %d and ran %d jobs", resp.StatusCode, len(host.runs))
	}
}

func TestOnlyListedFilesAreServed(t *testing.T) {
	ts, s, host := newTest(t, "")
	c := client(t)
	if resp, _ := do(t, c, "GET", ts.URL+"/files/"+"nonsense", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown id: %d", resp.StatusCode)
	}
	url := s.files.URL(host.output)
	resp, body := do(t, c, "GET", ts.URL+url, nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("listed output: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if _, err := png.Decode(bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	resp, body = do(t, c, "GET", ts.URL+url+"?w=64", nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" || len(body) == 0 {
		t.Fatalf("thumbnail: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	// Path tricks don't name files: ids are looked up, never joined.
	for _, p := range []string{"/files/..%2f..%2fetc%2fpasswd", "/files/" + filepath.Base(host.output)} {
		if resp, _ := do(t, c, "GET", ts.URL+p, nil); resp.StatusCode == http.StatusOK {
			t.Fatalf("%s was served", p)
		}
	}
}

func upload(t *testing.T, c *http.Client, url string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	return uploadMedia(t, c, url, "in.png", "image", data)
}
func uploadMedia(t *testing.T, c *http.Client, url, name, kind string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("kind", kind)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, url+"/api/uploads", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Crucible", "1")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func TestReferenceMediaUpload(t *testing.T) {
	ts, s, _ := newTest(t, "")
	for _, tc := range []struct{ name, kind, header string }{
		{"clip.mp4", "video", "....ftypisom"},
		{"sound.wav", "audio", "RIFF....WAVE"},
	} {
		resp, out := uploadMedia(t, ts.Client(), ts.URL, tc.name, tc.kind, []byte(tc.header))
		if resp.StatusCode != http.StatusOK {
			t.Fatal(resp.Status, out)
		}
		path, ok := s.uploads.path(out["id"].(string))
		if !ok || filepath.Ext(path) != filepath.Ext(tc.name) {
			t.Fatal(path)
		}
		if resp, _ := uploadMedia(t, ts.Client(), ts.URL, tc.name, tc.kind, []byte("invalid media file")); resp.StatusCode != http.StatusBadRequest {
			t.Fatal("accepted invalid media")
		}
	}
}

func TestImageUploadsAreImagesOnly(t *testing.T) {
	ts, s, host := newTest(t, "")
	c := client(t)
	if resp, _ := upload(t, c, ts.URL, []byte("#!/bin/sh\nrm -rf /\n")); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a script was accepted: %d", resp.StatusCode)
	}
	data, _ := os.ReadFile(host.output)
	// A few bytes can declare an image too large to decode.
	huge := bytes.Clone(data)
	binary.BigEndian.PutUint32(huge[16:], 60000)
	binary.BigEndian.PutUint32(huge[20:], 60000)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	if resp, out := upload(t, c, ts.URL, huge); resp.StatusCode != http.StatusBadRequest || !strings.Contains(fmt.Sprint(out["error"]), "megapixels") {
		t.Fatalf("a 3600 megapixel image was accepted: %d %v", resp.StatusCode, out)
	}
	resp, out := upload(t, c, ts.URL, data)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("png upload: %d %v", resp.StatusCode, out)
	}
	id, _ := out["id"].(string)
	p, ok := s.uploads.path(id)
	if !ok || filepath.Ext(p) != ".png" || out["width"] != float64(8) {
		t.Fatalf("upload stored as %q (%v) %v", p, ok, out)
	}
	// The run request can resolve uploads, and only uploads.
	do(t, c, "POST", ts.URL+"/api/run", map[string]any{"model": "m1", "values": map[string]any{}})
	req := host.runs[0]
	if got, ok := req.Upload(id); !ok || got != p {
		t.Fatalf("upload %s resolved to %q %v", id, got, ok)
	}
	if _, ok := req.Upload(host.output); ok {
		t.Fatal("a path resolved as an upload")
	}
}

func TestApplyStartsAndStops(t *testing.T) {
	s := New(&fakeHost{}, func(fn func()) { go fn() }, t.TempDir())
	if err := s.Apply(Config{Port: 0}, false); err != nil || s.Running() {
		t.Fatalf("disabled: running=%v err=%v", s.Running(), err)
	}
	// Port 0 means the default; use a free one instead.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	if err := s.Apply(Config{Port: port}, true); err != nil {
		t.Fatal(err)
	}
	if !s.Running() || s.Port() != port || s.LAN() {
		t.Fatalf("running=%v port=%d lan=%v", s.Running(), s.Port(), s.LAN())
	}
	other := New(&fakeHost{}, func(fn func()) { go fn() }, t.TempDir())
	if err := other.Apply(Config{Port: port}, true); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("second server on the same port: %v", err)
	}
	s.Stop()
	if s.Running() {
		t.Fatal("still running after Stop")
	}
}

func TestVirtualAdapters(t *testing.T) {
	for name, want := range map[string]bool{
		"vEthernet (WSL)": true, "vEthernet (Default Switch)": true, "docker0": true, "br-1a2b": true,
		"VirtualBox Host-Only Network": true, "VMware Network Adapter VMnet8": true, "tailscale0": true,
		"Wi-Fi": false, "Ethernet": false, "eth0": false, "wlan0": false, "en0": false, "Ethernet 2": false,
	} {
		if got := isVirtual(name); got != want {
			t.Errorf("isVirtual(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestHistoryActionsOnlyAcceptOutputIDs(t *testing.T) {
	ts, s, host := newTest(t, "")
	c := client(t)
	output := s.files.id(host.output)
	preview := filepath.Join(t.TempDir(), "preview.png")
	writePNG(t, preview)
	for _, endpoint := range []string{"inputs", "delete"} {
		url := ts.URL + "/api/history/" + endpoint
		for _, ids := range [][]string{nil, {host.output}, {output, s.files.id(preview)}} {
			resp, _ := do(t, c, "POST", url, map[string]any{"ids": ids})
			if resp.StatusCode < 400 {
				t.Fatalf("%s accepted %v", endpoint, ids)
			}
		}
		resp, data := do(t, c, "POST", url, map[string]any{"ids": []string{output}})
		if resp.StatusCode != http.StatusOK || bytes.Contains(data, []byte(host.output)) {
			t.Fatalf("response %d %s", resp.StatusCode, data)
		}
		if endpoint == "inputs" {
			var items []struct{ ID string }
			if err := json.Unmarshal(data, &items); err != nil || len(items) != 1 {
				t.Fatalf("registration: %s", data)
			}
			if path, ok := s.uploads.path(items[0].ID); !ok || path != host.output {
				t.Fatal("input missing")
			}
		}
	}
	if _, err := os.Stat(host.output); !os.IsNotExist(err) {
		t.Fatal("output still present")
	}
	if _, err := os.Stat(preview); err != nil {
		t.Fatal("removed preview")
	}
}
