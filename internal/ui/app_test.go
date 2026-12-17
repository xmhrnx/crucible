package ui

import (
	"image"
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
		check(store.ScreenEditor, "Form")
	}
	check(store.ScreenQueue, "Nothing waiting. Use Queue on the Create screen to line up jobs.")
	check(store.ScreenHistory, "No outputs yet")
	check(store.ScreenSettings, "Default output folder")
	check(store.ScreenSettings, "Check for updates")
	check(store.ScreenLogs, "Logs")
	check(store.ScreenDownloads, "No downloads")
	check(store.ScreenPrompts, "Prompts per image")
}
