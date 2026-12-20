package run

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

func TestLiveRecent(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	j := &jobs.Job{ID: "one", ManifestPath: "current"}
	s := &store.Store{Runner: &jobs.Runner{Current: j}, Images: store.NewImageCache(nil, 10)}
	o := newOutputStrip(s)
	check := func(want bool) {
		t.Helper()
		elements.BeginFrame()
		defer elements.EndFrame()
		elements.BeginSemantics()
		o.View("current", s.Viewing).Layout(layout.Context{
			Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(340, 120)),
		})
		found := false
		for _, n := range elements.EndSemantics() {
			if n.Label == "Live" {
				found = true
			}
		}
		if found != want {
			t.Fatalf("Live tile visible = %t, want %t", found, want)
		}
	}
	check(true)
	s.Viewing = "previous.png"
	o.recent.entries = []jobs.HistoryEntry{{}}
	check(true)
	j.Warmup = true
	check(false)
	j.Warmup = false
	j.ManifestPath = "other"
	check(false)
	s.Runner.Current = nil
	check(false)
}

func TestStableLoading(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	var height int
	j := &jobs.Job{ManifestPath: "current", Manifest: &manifest.Manifest{Name: "Test"}, Phase: engine.PhaseLoad, Started: time.Now().Add(-time.Minute)}
	c := &engineControls{s: &store.Store{Runner: &jobs.Runner{Current: j}}}
	check := func(detail string) {
		t.Helper()
		elements.BeginFrame()
		defer elements.EndFrame()
		elements.BeginSemantics()
		dims := progressCard(c.s.Runner).Layout(layout.Context{
			Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(320, 800)},
		})
		for _, n := range elements.EndSemantics() {
			if j.Activity != "" && strings.Contains(n.Label, j.Activity) {
				t.Errorf("log leaked into loading card: %q", n.Label)
			}
		}
		if height != 0 && dims.Size.Y != height {
			t.Errorf("loading card jumped from %d to %d", height, dims.Size.Y)
		}
		height = dims.Size.Y
		if phaseLabel(j) != "Loading model" || !c.warming(j.ManifestPath) || progressDetail(j) != detail || phaseElapsed(j) < time.Minute {
			t.Fatalf("unstable loading status: %s / %s", phaseLabel(j), progressDetail(j))
		}
	}
	check("Test")
	j.Reading = &jobs.Reading{File: "weights.gguf", Tensors: 3, Total: 8}
	j.Activity = "loading tensors from weights.gguf"
	j.Segments = 3
	c.s.Runner.Notice = "Reloading model"
	j.LoadDone, j.LoadTotal = 3, 8
	check("3 / 8 tensors")
	j.Reading = nil
	c.s.Runner.Notice = ""
	j.Activity = "computing condition graph"
	j.Phases = []jobs.PhaseTime{{Phase: engine.PhaseLoad}}
	j.Phase = engine.PhaseEncode
	check("3 / 8 tensors")
	j.Phase = engine.PhaseSample
	j.Step, j.Total = 1, 7
	if c.warming(j.ManifestPath) || !strings.Contains(phaseLabel(j), "step 1 of 7") {
		t.Fatal("sampling still shown as loading")
	}
	j.Warmup = true
	check("3 / 8 tensors")
}
