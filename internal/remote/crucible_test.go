package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/settings"
	"crucible/internal/webui"
	"crucible/internal/worker"
)

type testHost struct {
	webui.Host
	output    string
	submitted chan webui.RunRequest
	canceled  chan string
	running   bool
}

func (h *testHost) State(webui.Files) webui.State {
	return webui.State{Models: []webui.Model{{ID: "model", Name: "Desktop"}}}
}
func (h *testHost) Model(string) (webui.ModelDetail, error) {
	return webui.ModelDetail{
		Model: webui.Model{ID: "model", Name: "Desktop", Architecture: "sd1"},
		Fields: []webui.Field{
			{ID: "prompt", Type: "text", Bind: "prompt"},
			{ID: "seed", Type: "seed", Bind: "seed"},
			{ID: "photo", Type: "image", Bind: "init_image", Modes: []string{"single", "batch"}},
		},
		Values:  map[string]json.RawMessage{"prompt": json.RawMessage(`"old"`), "photo": json.RawMessage(`{"mode":"batch","paths":["/private"],"folder":"/private"}`)},
		Presets: []string{"sky"},
	}, nil
}
func (h *testHost) Preset(string, string) (map[string]json.RawMessage, error) {
	return map[string]json.RawMessage{"prompt": json.RawMessage(`"sky"`), "photo": json.RawMessage(`{"mode":"batch","paths":["/another"]}`)}, nil
}
func (h *testHost) Run(req webui.RunRequest) (webui.RunResult, error) {
	h.submitted <- req
	return webui.RunResult{Jobs: []string{"j1"}}, nil
}
func (h *testHost) Job(f webui.Files, id string) (webui.JobView, bool) {
	if h.running {
		return webui.JobView{ID: id, Status: "running", Preview: f.URL(h.output), Step: 2, Total: 5}, true
	}
	return webui.JobView{ID: id, Status: "done", Outputs: []string{f.URL(h.output)}}, true
}
func (h *testHost) Cancel(id string) error { h.canceled <- id; return nil }

func testImage(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 6))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func file(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func hostServer(t *testing.T, running bool) (*testHost, settings.Remote) {
	t.Helper()
	h := &testHost{output: file(t, "out.png", testImage(t)), submitted: make(chan webui.RunRequest, 2), canceled: make(chan string, 1), running: running}
	s := webui.New(h, func(fn func()) { fn() }, t.TempDir())
	t.Cleanup(s.Stop)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	hash, err := webui.HashPassword("test-pass")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(webui.Config{Port: port, HTTPS: true, TLSDir: t.TempDir(), PasswordHash: hash}, true); err != nil {
		t.Fatal(err)
	}
	urls, _, err := s.Addresses()
	if err != nil {
		t.Fatal(err)
	}
	return h, settings.Remote{Provider: Crucible, URL: urls[0], Certificate: s.CertificatePEM()}
}

func TestCrucibleTLSQueueAndHistory(t *testing.T) {
	h, cfg := hostServer(t, false)
	untrusted := cfg
	untrusted.Certificate = ""
	var review *CertificateReview
	if _, err := Connect(t.Context(), "Workstation", untrusted, "test-pass", ""); !errors.As(err, &review) || review.Server != untrusted || review.Certificate != cfg.Certificate || len(review.Fingerprint) != 95 {
		t.Fatalf("expected review of the host certificate, got %v", err)
	}
	cfg.Certificate = review.Certificate
	if _, err := Connect(t.Context(), "Workstation", cfg, "", ""); err == nil {
		t.Fatal("missing password accepted")
	}
	c, err := Connect(t.Context(), "Workstation", cfg, "test-pass", "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m := c.Models[0]
	vals, err := m.Preset(t.Context(), "sky", m.Defaults)
	if err != nil || vals["prompt"] != "sky" {
		t.Fatalf("preset: %v %+v", err, vals)
	}
	iv := vals["photo"].(jobs.ImageValue)
	if iv.Mode != engine.ModeBatch || iv.Folder != "" || len(iv.Paths) > 0 {
		t.Fatalf("remote supplied paths: %+v", iv)
	}
	iv.Paths = []string{file(t, "a.png", testImage(t)), file(t, "b.png", testImage(t))}
	iv.PerImage = map[string]jobs.ImageOverride{iv.Paths[1]: {Prompt: "moon"}}
	vals["photo"] = iv
	vals["seed"] = jobs.SeedValue{Seed: 8, Mode: "increment"}
	js, _, err := jobs.PlanRemote(m.Entry.Doc, vals, m)
	if err != nil || len(js) != 2 {
		t.Fatalf("batch planning %v, %d", err, len(js))
	}
	history, err := jobs.OpenHistory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 8)
	runner := jobs.NewRunner(worker.NewClient("", nil, func(fn func()) { posted <- fn }), &settings.Settings{OutputFolder: t.TempDir()}, history, t.TempDir())
	runner.Command = func(string) (string, []string, []string, error) {
		t.Fatal("local worker started")
		return "", nil, nil, nil
	}
	runner.Enqueue(js...)
	timeout := time.After(5 * time.Second)
	for runner.Working() {
		select {
		case fn := <-posted:
			fn()
		case <-timeout:
			t.Fatal("timed out")
		}
	}
	if len(history.Entries) != 2 {
		t.Fatalf("history missing %s %s", js[0].Err, js[1].Err)
	}
	for i, j := range js {
		if j.Status != jobs.Done || j.Remote != nil {
			t.Fatalf("job state %v %s", j.Status, j.Err)
		}
		req := <-h.submitted
		data, _ := json.Marshal(req)
		if bytes.Contains(data, []byte(iv.Paths[i])) || bytes.Contains(data, []byte("test-pass")) {
			t.Fatal("private data leaked to run request")
		}
		var media struct{ Uploads []string }
		if json.Unmarshal(req.Values["photo"], &media) != nil || len(media.Uploads) != 1 {
			t.Fatalf("bad uploads: %s", data)
		}
		if _, ok := req.Upload(media.Uploads[0]); !ok {
			t.Fatal("upload missing")
		}
		rec, err := jobs.ReadRecord(j.Outputs[0].Path)
		if err != nil || rec.Backend != "remote" || rec.Seed != int64(8+i) || rec.Params.Width != 8 || rec.Params.Prompt != []string{"sky", "moon"}[i] {
			t.Fatalf("record %+v, %v", rec, err)
		}
		b, _ := json.Marshal([]any{rec, c.Config()})
		if strings.Contains(string(b), "test-pass") {
			t.Fatal("credentials persisted")
		}
	}
}

func TestRemoteCancel(t *testing.T) {
	h, cfg := hostServer(t, true)
	c, err := Connect(t.Context(), "Workstation", cfg, "test-pass", "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m := c.Models[0]
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err = m.Generate(ctx, jobs.RemoteRequest{Dir: t.TempDir(), Manifest: m.Entry.Doc.Manifest, Values: m.Defaults}, func(p jobs.RemoteProgress) {
		if p.Step == 2 {
			if p.Preview == "" {
				t.Error("missing preview")
			}
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	select {
	case id := <-h.canceled:
		if id != "j1" {
			t.Fatal(id)
		}
	default:
		t.Fatal("no server cancellation")
	}
}
