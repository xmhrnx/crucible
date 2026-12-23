package ui

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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
)

func renderScreen(root *Root, screen store.Screen) []string {
	root.s.Go(screen)
	elements.BeginFrame()
	defer elements.EndFrame()
	elements.BeginSemantics()
	root.View().Layout(layout.Context{
		Ops: new(op.Ops), Now: time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1280, 800)),
	})
	var labels []string
	for _, n := range elements.EndSemantics() {
		if n.Label != "" {
			labels = append(labels, n.Label)
		}
	}
	return labels
}

func TestDesktopScreens(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	if err := theme.RegisterIcons(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	history, err := jobs.OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := giode.New(giode.Config{})
	cfg := settings.Defaults()
	client := worker.NewClient("", nil, app.Post)
	root := newRoot(app, jobs.NewRunner(client, cfg, history, dir), cfg)
	s := root.s
	check := func(screen store.Screen, want string) {
		t.Helper()
		if labels := renderScreen(root, screen); !slices.Contains(labels, want) {
			t.Errorf("screen %d missing %q in %v", screen, want, labels)
		}
	}
	check(store.ScreenRun, "No model selected")
	for _, tc := range []struct{ file, action string }{
		{"chroma.json", "Generate"},
		{"wan-2.2-ti2v.json", "Generate video"},
	} {
		doc, err := manifest.Load(filepath.Join("../../examples", tc.file))
		if err != nil {
			t.Fatal(err)
		}
		s.Entries = append(s.Entries, &library.Entry{Doc: doc})
		s.Active = doc.Path
		check(store.ScreenRun, tc.action)
		check(store.ScreenRun, "Sampler")
		check(store.ScreenRun, "Scheduler")
		check(store.ScreenEditor, "Form")
	}
	check(store.ScreenWorkflows, "Add model")
	check(store.ScreenWorkflows, "Run workflow")
	check(store.ScreenQueue, "Nothing waiting. Use Queue on the Create screen to line up jobs.")
	check(store.ScreenHistory, "No outputs yet")
	check(store.ScreenSettings, "Default output folder")
	check(store.ScreenSettings, "Check for updates")
	check(store.ScreenSettings, "Add enhancer")
	check(store.ScreenLogs, "Logs")
	check(store.ScreenDownloads, "No downloads")
	check(store.ScreenPrompts, "Prompts per image")
	check(store.ScreenSettings, "Connect")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"data":[{"id":"gpt-image-1"}]}`) }))
	defer ts.Close()
	c, err := remote.Connect(t.Context(), "Studio", settings.Remote{Provider: remote.Images, URL: ts.URL}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := s.UseRemote(c); err != nil {
		t.Fatal(err)
	}
	second, err := remote.Connect(t.Context(), "Office", c.Config(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := s.UseRemote(second); err != nil {
		t.Fatal(err)
	}
	check(store.ScreenRun, "Remote · Studio")
	check(store.ScreenRun, "Remote · Office")
	if len(s.Models()) != 4 || s.Active != c.Models[0].Entry.Doc.Path {
		t.Fatal("adding a second connection changed the first selection")
	}
	if labels := renderScreen(root, store.ScreenRun); !slices.Contains(labels, "Generate") || slices.Contains(labels, "Save as preset") || slices.Contains(labels, "Edit manifest") {
		t.Fatalf("remote actions: %v", labels)
	}
	check(store.ScreenSettings, "Disconnect")
	s.OpenEnhancers()
	if s.Screen != store.ScreenSettings {
		t.Fatal("enhancer shortcut did not open settings")
	}
	check(store.ScreenSettings, "Ollama")
	if st := store.NewWebHost(s).State(nil); len(st.Models) != 2 || st.Active != "" {
		t.Fatal("remote models exposed on web server")
	}
}
