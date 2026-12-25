package queue

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

func TestClearQueueClick(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	if err := theme.RegisterIcons(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                       string
		width                      int
		pending, finished, running bool
	}{
		{"pending", 900, true, false, false},
		{"finished only", 900, false, true, false},
		{"mixed while running", 900, true, true, true},
		{"phone", 320, true, true, true},
		{"phone paused", 320, true, false, false},
		{"phone finished only", 320, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &manifest.Manifest{Name: "Test", Architecture: "sdxl"}
			paused := tc.pending && !tc.running
			r := &jobs.Runner{Paused: paused, Client: worker.NewClient("", nil, nil)}
			mobile := tc.width == 320
			sc := New(&store.Store{Runner: r, Mobile: mobile})
			var router input.Router
			frame := func() map[string]giode.SemanticNode {
				var ops op.Ops
				elements.BeginSemantics()
				giode.Frame(layout.Context{
					Ops: &ops, Now: time.Now(), Source: router.Source(),
					Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(image.Pt(tc.width, 720)),
				}, sc.View())
				router.Frame(&ops)
				nodes := map[string]giode.SemanticNode{}
				for _, n := range elements.EndSemantics() {
					nodes[n.Label] = n
				}
				return nodes
			}
			if tc.running {
				r.Current = &jobs.Job{ID: "running", Manifest: m, Status: jobs.Running, Started: time.Now()}
			}
			current := r.Current
			if n, ok := frame()["Clear"]; ok && !n.Disabled {
				t.Fatal("Clear is active with no pending or finished jobs")
			}
			if tc.pending {
				r.Queue = []*jobs.Job{{ID: "waiting", Manifest: m}, {ID: "held", Manifest: m, Paused: true}}
			}
			if tc.finished {
				r.Recent = []*jobs.Job{
					{ID: "done", Manifest: m, Status: jobs.Done},
					{ID: "failed", Manifest: m, Status: jobs.Failed, Err: "old error"},
					{ID: "canceled", Manifest: m, Status: jobs.Canceled},
				}
			}
			nodes := frame()
			clearButton := nodes["Clear"]
			if clearButton.Disabled || clearButton.Bounds.Empty() || clearButton.Bounds.Max.X > tc.width {
				t.Fatalf("Clear unavailable: %v, disabled=%v", clearButton.Bounds, clearButton.Disabled)
			}
			pause := "Pause queue"
			if r.Paused {
				pause = "Resume queue"
			}
			if b := nodes[pause].Bounds; b.Empty() || b.Max.X > tc.width || b.Overlaps(clearButton.Bounds) {
				t.Fatalf("header controls overlap or clip: %v %v", clearButton.Bounds, b)
			}
			pos := f32.Pt(float32(clearButton.Bounds.Min.X+clearButton.Bounds.Dx()/2), float32(clearButton.Bounds.Min.Y+clearButton.Bounds.Dy()/2))
			source := pointer.Mouse
			if mobile {
				source = pointer.Touch
			}
			router.Queue(pointer.Event{Kind: pointer.Press, Source: source, Position: pos, Buttons: pointer.ButtonPrimary})
			frame()
			router.Queue(pointer.Event{Kind: pointer.Release, Source: source, Position: pos})
			frame()
			nodes = frame()
			if len(r.Queue) != 0 || r.Paused != paused || r.Current != current || (current != nil && current.Cancelling) {
				t.Fatal("Clear failed to remove pending jobs or changed running state")
			}
			if _, ok := nodes["Finished this session"]; ok || !nodes["old error"].Bounds.Empty() {
				t.Fatal("finished jobs still shown")
			}
			if n, ok := nodes["Clear"]; ok && !n.Disabled {
				t.Fatal("Clear still active with no rows left")
			}
			if tc.finished && (len(r.Recent) != 3 || r.Recent[0].ID != "done") {
				t.Fatal("clearing the view lost a job needed by remote clients")
			}
			r.Recent = append([]*jobs.Job{{ID: "new", Manifest: m, Status: jobs.Failed, Err: "new error"}}, r.Recent...)
			nodes = frame()
			if nodes["new error"].Bounds.Empty() || !nodes["old error"].Bounds.Empty() || nodes["Clear"].Bounds.Empty() || nodes["Clear"].Disabled {
				t.Fatal("expected only new jobs after clearing")
			}
		})
	}
}
