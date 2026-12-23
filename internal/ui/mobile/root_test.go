package mobile

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestMobileScreens(t *testing.T) {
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
	if err := seed(cfg.ManifestFolders[0]); err != nil {
		t.Fatal(err)
	}
	app := giode.New(giode.Config{EdgeToEdge: true})
	hist, err := jobs.OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := newRoot(app, jobs.NewRunner(worker.NewClient("", nil, app.Post), cfg, hist, dir), cfg)
	s := r.s
	s.Entries = library.Scan(cfg.ManifestFolders)
	if len(s.Entries) != 2 {
		t.Fatalf("found %d starters", len(s.Entries))
	}
	for _, e := range s.Entries {
		if issues := manifest.Validate(e.Doc, false); issues.HasErrors() {
			t.Fatal(issues)
		}
		downloads := store.MissingDownloads(e)
		if len(downloads) == 0 {
			t.Fatalf("no download for %v", e.Doc.Path)
		}
		for _, d := range downloads {
			if d.Size <= 0 || len(d.SHA256) != 64 {
				t.Fatalf("missing download integrity data for %s", d.Label)
			}
		}
	}
	if f := s.ActiveForm(); f == nil || f.Manifest.Architecture != "sd1" {
		t.Fatal("first launch must use the smaller checkpoint")
	}
	r.previous = store.ScreenDownloads
	s.Go(store.ScreenSettings)
	for _, want := range []store.Screen{store.ScreenDownloads, store.ScreenModels, store.ScreenRun} {
		r.back()
		if s.Screen != want {
			t.Fatalf("Back landed on %v, want %v", s.Screen, want)
		}
	}
	for _, size := range []image.Point{{320, 568}, {390, 844}, {844, 390}, {768, 1024}, {1194, 834}} {
		for _, tc := range []struct {
			screen store.Screen
			want   string
		}{
			{store.ScreenRun, "Generate"}, {store.ScreenRun, "Sampler"}, {store.ScreenRun, "Scheduler"}, {store.ScreenWorkflows, "Run workflow"}, {store.ScreenModels, "Import JSON"}, {store.ScreenDownloads, "Clear finished"}, {store.ScreenQueue, "Pause queue"}, {store.ScreenHistory, "No outputs yet"}, {store.ScreenSettings, "CPU threads"}, {store.ScreenSettings, "Add enhancer"},
		} {
			s.Go(tc.screen)
			elements.BeginFrame()
			elements.BeginSemantics()
			r.View().Layout(layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)})
			var labels []string
			for _, n := range elements.EndSemantics() {
				if n.Label != "" {
					labels = append(labels, n.Label)
				}
			}
			elements.EndFrame()
			for _, label := range []string{"Create", "History", tc.want} {
				if !slices.Contains(labels, label) {
					t.Fatalf("%v %d missing %q in %v", size, tc.screen, label, labels)
				}
			}
			if slices.Contains(labels, "Edit manifest") || slices.Contains(labels, "Open folder") {
				t.Fatalf("desktop controls leaked: %v", labels)
			}
		}
	}
	local := s.Active
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"data":[{"id":"sora-2"}]}`) }))
	defer ts.Close()
	c, err := remote.Connect(t.Context(), "Studio", settings.Remote{Provider: remote.Videos, URL: ts.URL}, "session-key", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UseRemote(c); err != nil {
		t.Fatal(err)
	}
	if !s.ActiveForm().IsRemote() || len(s.Models()) != 3 || s.Settings.LastManifest != local {
		t.Fatal("remote models replaced local state")
	}
	for _, size := range []image.Point{{320, 568}, {768, 1024}} {
		elements.BeginFrame()
		elements.BeginSemantics()
		r.View().Layout(layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)})
		var labels []string
		for _, n := range elements.EndSemantics() {
			labels = append(labels, n.Label)
		}
		elements.EndFrame()
		if !slices.Contains(labels, "Generate video") {
			t.Errorf("%v remote video unavailable %v", size, labels)
		}
	}
	office, err := remote.Connect(t.Context(), "Office", c.Config(), "other-key", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UseRemote(office); err != nil {
		t.Fatal(err)
	}
	s.Go(store.ScreenModels)
	elements.BeginFrame()
	elements.BeginSemantics()
	r.View().Layout(layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(320, 844))})
	var models []string
	for _, n := range elements.EndSemantics() {
		models = append(models, n.Label)
	}
	elements.EndFrame()
	if !slices.Contains(models, "Remote · Office") || !slices.Contains(models, "Remote · Studio") {
		t.Fatalf("missing connections: %v", models)
	}
	s.Disconnect(office)
	s.Disconnect(c)
	if s.Active != local || s.ActiveForm().IsRemote() || len(s.Models()) != 2 {
		t.Fatal("disconnect did not restore local selection")
	}

}

func TestMobileCheckpoint(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "test.safetensors")
	if err := os.WriteFile(src, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := importCheckpoint(src, "sd1", dir, filepath.Join(dir, "models"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if issues := manifest.Validate(doc, false); issues.HasErrors() {
		t.Fatal(issues)
	}
	files, err := doc.Manifest.Components.Model.Path.Expand(dir)
	if err != nil || len(files) != 1 || !store.FileExists(files[0]) {
		t.Fatalf("%v %v", files, err)
	}
}

func TestContainerMove(t *testing.T) {
	base := t.TempDir()
	old, current := filepath.Join(base, "old"), filepath.Join(base, "current")
	cfg, err := settings.LoadMobile(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed(cfg.ManifestFolders[0]); err != nil {
		t.Fatal(err)
	}
	cfg.LastManifest = filepath.Join(cfg.ManifestFolders[0], "sdxl.json")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	h, err := jobs.OpenMobileHistory(old)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(cfg.OutputFolder, "images", "result.png")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.Add(jobs.HistoryEntry{Path: file, Record: jobs.Record{ManifestPath: cfg.LastManifest}}); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(cfg.OutputFolder, "images", "remote.mp4")
	if err := os.WriteFile(video, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.Add(jobs.HistoryEntry{Path: video, Record: jobs.Record{ManifestPath: "remote://test"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(old, current); err != nil {
		t.Fatal(err)
	}
	cfg, err = settings.LoadMobile(current)
	if err != nil {
		t.Fatal(err)
	}
	h, err = jobs.OpenMobileHistory(current)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Entries) != 2 || h.Entries[1].Record.ManifestPath != "remote://test" || h.Entries[1].Path != filepath.Join(current, "outputs", "images", "remote.mp4") || h.Entries[0].Path != filepath.Join(current, "outputs", "images", "result.png") ||
		h.Entries[0].Record.ManifestPath != cfg.LastManifest || cfg.LastManifest != filepath.Join(current, "manifests", "sdxl.json") {
		t.Fatalf("lost history after container move: %+v", h.Entries)
	}
}
