package workflows

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/remote"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
	"crucible/internal/workflow"
)

func newScreen(t *testing.T) (*Screen, func()) {
	t.Helper()
	giode.UseGofont()
	theme.Apply("dark")
	if err := theme.RegisterIcons(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg, err := settings.LoadMobile(dir)
	if err != nil {
		t.Fatal(err)
	}
	hist, err := jobs.OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 32)
	r := jobs.NewRunner(worker.NewClient("", nil, func(fn func()) { posted <- fn }), cfg, hist, t.TempDir())
	s := store.New(giode.New(giode.Config{}), r, cfg, giode.Toaster())
	sc := New(s)
	return sc, func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatalf("stalled: %s %s", sc.status(), sc.message)
		}
	}
}

func screenLabels(sc *Screen, width int) []string {
	elements.BeginFrame()
	defer elements.EndFrame()
	elements.BeginSemantics()
	sc.View().Layout(layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, 1150))})
	var labels []string
	for _, n := range elements.EndSemantics() {
		if n.Label != "" {
			labels = append(labels, n.Label)
		}
	}
	return labels
}

func TestPromptToImageEditAndVideo(t *testing.T) {
	sc, drain := newScreen(t)
	var calls []string
	var serverError string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			io.WriteString(w, `{"data":[{"id":"gpt-image-1"},{"id":"sora-2"}]}`)
			return
		}
		calls = append(calls, r.URL.Path)
		switch r.URL.Path {
		case "/chat/completions":
			var req struct {
				Model    string
				Messages []struct{ Role, Content string }
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "local:small" || len(req.Messages) != 2 || req.Messages[1].Content != "forest" || !strings.Contains(req.Messages[0].Content, "dawn") || r.Header.Get("Authorization") != "Bearer private-chat-key" {
				t.Error("wrong chat request")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"A misty forest at dawn"}}]}`)
			return
		case "/images/generations":
			var req map[string]string
			if json.NewDecoder(r.Body).Decode(&req) != nil || req["prompt"] != "A misty forest at dawn" || req["size"] != "1536x1024" {
				t.Errorf("generation: %v", req)
			}
		case "/images/edits", "/videos":
			key, wantPrompt, wantRed := "image", "add a fox", uint8(33)
			if r.URL.Path == "/videos" {
				key, wantPrompt, wantRed = "input_reference", "slow pan", 77
			}
			f, _, err := r.FormFile(key)
			if err != nil {
				t.Error(err)
				http.Error(w, "missing image", http.StatusBadRequest)
				return
			}
			defer f.Close()
			img, err := png.Decode(f)
			if err != nil || color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA).R != wantRed || r.FormValue("prompt") != wantPrompt {
				t.Errorf("incorrect output passed to %s", r.URL.Path)
			}
			if r.URL.Path == "/videos" {
				if r.FormValue("seconds") != "8" {
					t.Error("lost video settings")
				}
				io.WriteString(w, `{"id":"video","status":"completed"}`)
				return
			}
		case "/videos/video/content":
			io.WriteString(w, "0000ftypisom")
			return
		default:
			serverError = r.URL.Path
			http.NotFound(w, r)
			return
		}
		img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
		red := uint8(33)
		if r.URL.Path == "/images/edits" {
			red = 77
		}
		img.Set(0, 0, color.NRGBA{R: red, A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": buf.Bytes()}}})
	}))
	defer server.Close()
	connect := func(provider, models, key string) *remote.Client {
		t.Helper()
		c, err := remote.Connect(t.Context(), provider, settings.Remote{Provider: provider, URL: server.URL, Models: models}, key, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		if err = sc.s.UseRemote(c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	localPath := sc.s.Active
	text := connect(remote.Chat, "local:small", "private-chat-key")
	if len(sc.s.Models()) != 0 || sc.s.Active != localPath {
		t.Fatal("a text connection took over Create")
	}
	images := connect(remote.Images, "", "")
	video := connect(remote.Videos, "", "")
	if len(sc.s.Models()) != 2 {
		t.Fatal("text model leaked into image/video models")
	}
	sc.s.ActiveForm().Set("prompt", "unrelated")
	sc.add(true)
	sc.selected.form.Set("prompt", "forest")
	sc.selected.form.Set("instructions", "dawn")
	sc.add(false)
	sc.selected.form.Set("size", "1536x1024")
	sc.add(false)
	sc.selected.form.Set("prompt", "add a fox")
	sc.add(false)
	sc.choose(sc.selected, video.Models[0].Entry.Doc.Path)
	sc.selected.form.Set("prompt", "slow pan")
	sc.selected.form.Set("seconds", "8")
	sc.name.SetText("Forest sequence")
	for _, width := range []int{320, 860, 1120} {
		labels := screenLabels(sc, width)
		if width < 760 {
			sc.tabs.SetSelected(0)
			labels = append(labels, screenLabels(sc, width)...)
			sc.tabs.SetSelected(1)
		}
		for _, want := range []string{"Run workflow", "Input image source", "Duplicate", "Add model"} {
			if !slices.Contains(labels, want) {
				t.Fatalf("%d missing %s: %v", width, want, labels)
			}
		}
	}
	sc.save()
	for sc.saving {
		drain()
	}
	if sc.message != "" || len(sc.saved) != 1 {
		t.Fatalf("save: %s", sc.message)
	}
	data, err := os.ReadFile(filepath.Join(sc.s.Settings.WorkflowsDir(), sc.id+".json"))
	if err != nil || bytes.Contains(data, []byte("private-chat-key")) {
		t.Fatalf("unsafe file %v", err)
	}
	sc.load(workflow.Document{})
	sc.load(sc.saved[0])
	sc.move(sc.steps[1], 0)
	sc.start()
	if sc.running != nil || !strings.Contains(sc.message, "earlier") || len(calls) != 0 {
		t.Fatalf("bad link not caught: %s", sc.message)
	}
	sc.move(sc.steps[0], 2)
	sc.start()
	if sc.running == nil || !sc.s.RemoteBusy(video) || !sc.s.RemoteBusy(text) || !sc.s.RemoteBusy(images) {
		t.Fatalf("missing workflow locks: %s", sc.message)
	}
	sc.steps[2].form.Set("prompt", "mutated during run")
	for sc.busy() {
		drain()
	}
	if sc.message != "" || len(sc.results) != 4 || len(sc.s.Runner.History.Entries) != 3 {
		t.Fatalf("workflow incomplete: %v %q %s", calls, sc.message, serverError)
	}
	want := []string{"/chat/completions", "/images/generations", "/images/edits", "/videos", "/videos/video/content"}
	if !slices.Equal(calls, want) || sc.s.ActiveForm().Values["prompt"] != "unrelated" || sc.s.RemoteBusy(text) || sc.s.RemoteBusy(video) {
		t.Fatalf("unexpected sequence: %v", calls)
	}
	if got := sc.results[sc.steps[3].ID].Paths; len(got) != 1 || !store.IsVideo(got[0]) {
		t.Fatalf("video: %v", got)
	}
	sc.s.Disconnect(video)
	sc.start()
	if sc.running != nil || !strings.Contains(sc.message, "unavailable") {
		t.Fatalf("disconnected server not detected: %s", sc.message)
	}
}

func TestCancelEnhancementStopsSequence(t *testing.T) {
	sc, drain := newScreen(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"late reply"}}]}`)
	}))
	defer ts.Close()
	client, err := remote.Connect(t.Context(), "Local", settings.Remote{Provider: remote.Chat, URL: ts.URL, Models: "test"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := sc.s.UseRemote(client); err != nil {
		t.Fatal(err)
	}
	sc.add(true)
	sc.selected.form.Set("prompt", "first")
	sc.duplicate(sc.selected)
	sc.selected.form.Set("prompt", "second")
	if sc.steps[0].form.Values["prompt"] != "first" {
		t.Fatal("duplicate shares form values")
	}
	sc.start()
	if sc.running == nil {
		t.Fatal(sc.message)
	}
	sc.stop()
	drain()
	if sc.busy() || sc.s.RemoteBusy(client) || len(sc.results) != 0 || !strings.Contains(sc.message, "Stopped at step 1") {
		t.Fatalf("canceled workflow advanced: %s", sc.message)
	}
}

func TestIndependentManualInputs(t *testing.T) {
	sc, _ := newScreen(t)
	doc, err := manifest.Load("../../../../examples/wan-2.2-ti2v.json")
	if err != nil {
		t.Fatal(err)
	}
	sc.s.Entries = []*library.Entry{{Doc: doc}}
	sc.s.Active = doc.Path
	sc.add(false)
	sc.selected.form.Set("init", jobs.ImageValue{Mode: "single", Paths: []string{"one.png"}})
	sc.selected.form.Set("prompt", "A")
	sc.duplicate(sc.selected)
	sc.selected.form.Set("init", jobs.ImageValue{Mode: "single", Paths: []string{"two.png"}})
	sc.selected.form.Set("prompt", "B")
	sc.selected.advanced = true
	if sc.steps[0].form.Images().Paths[0] != "one.png" || sc.steps[0].form.Values["prompt"] != "A" || len(sc.s.ActiveForm().Images().Paths) != 0 {
		t.Fatal("form state crossed between steps or into Create")
	}
	for _, width := range []int{320, 1024} {
		labels := screenLabels(sc, width)
		if !slices.Contains(labels, "two.png") || !slices.Contains(labels, "Copy settings from Create") {
			t.Fatalf("%d missing manual controls: %v", width, labels)
		}
	}
}
