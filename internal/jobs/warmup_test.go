package jobs

import (
	"testing"
	"time"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/settings"
	"crucible/internal/worker"
)

// A warm-up is the form's job cut to one small step: same model and
// LoRAs, the batch's first image, no passes, and nothing required.
func TestWarmupJob(t *testing.T) {
	_, imgs := images(t, "a.png", "b.png")
	m := batchManifest(true)
	for i := range m.Inputs {
		m.Inputs[i].Required = true
	}
	m.Stages = []engine.Stage{{UntilStep: 4}, {}}
	v := Defaults(m)
	v["steps"] = 30
	v["image"] = ImageValue{Mode: engine.ModeBatch, Paths: imgs}
	j, err := WarmupJob(&manifest.Doc{Path: "/x/t.json", Manifest: m}, v)
	if err != nil {
		t.Fatal(err)
	}
	p := j.Params
	if !j.Warmup || p.SampleSteps != 1 || p.Width != warmupSide || p.Height != warmupSide || p.Prompt == "" ||
		len(p.Stages) != 0 || len(p.RefImages) != 1 || p.RefImages[0] != imgs[0] {
		t.Fatalf("warm-up %+v (warmup %v)", p, j.Warmup)
	}
	if !m.Inputs[0].Required {
		t.Error("the warm-up changed the form's manifest")
	}
}

// After the idle time the model is freed: the worker too unless the
// settings keep it; never while busy.
func TestUnloadIdle(t *testing.T) {
	for _, keep := range []bool{false, true} {
		r := &Runner{Settings: &settings.Settings{KeepWorkerAlive: keep}, Client: &worker.Client{}, Loaded: &Loaded{Key: "k"}}
		r.changed()
		if r.IdleFor() <= 0 {
			t.Fatal("holding a model while idle should start the idle clock")
		}
		if r.UnloadIdle(time.Hour) {
			t.Fatal("unloaded before the idle time")
		}
		r.idleSince.Store(time.Now().Add(-2 * time.Hour).UnixNano())
		r.Current = &Job{}
		if r.UnloadIdle(time.Hour) {
			t.Fatal("unloaded while a job runs")
		}
		r.Current = nil
		if !r.UnloadIdle(time.Hour) && !keep {
			t.Fatal("not unloaded after the idle time")
		}
		if r.UnloadIdle(0) {
			t.Error("0 means never")
		}
		r.changed()
		if r.IdleFor() != 0 && r.Loaded == nil && !keep {
			t.Error("holding nothing, the idle clock should stop")
		}
	}
}

// A warm-up waiting for the same model isn't queued twice; it goes first.
func TestPreloadQueuesOnce(t *testing.T) {
	r := &Runner{Settings: &settings.Settings{}, Client: &worker.Client{}, State: WorkerStarting, Queue: []*Job{{ID: "real"}}}
	w := &Job{ID: "w", Warmup: true, ManifestPath: "/m.json", Manifest: &manifest.Manifest{}}
	if !r.Preload(w) || r.Queue[0] != w {
		t.Fatalf("queue %v", r.Queue)
	}
	if r.Preload(&Job{Warmup: true, ManifestPath: "/m.json", Manifest: &manifest.Manifest{}}) {
		t.Error("a second warm-up for the same model was queued")
	}
}
