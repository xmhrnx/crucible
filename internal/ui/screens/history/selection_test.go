package history

import (
	"image"
	"slices"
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
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

func TestHistoryCheckbox(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	for _, width := range []int{1024, 320} {
		h, err := jobs.OpenHistory(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		add := func(path string) {
			if err := h.Add(jobs.HistoryEntry{Path: path, Record: jobs.Record{ManifestID: "m", ManifestName: "M"}}); err != nil {
				t.Fatal(err)
			}
		}
		add("a.png")
		add("b.png")
		sc := New(&store.Store{Runner: &jobs.Runner{History: h}, Images: store.NewImageCache(func(func()) {}, 16), Mobile: width == 320}, nil)
		var router input.Router
		frame := func() []giode.SemanticNode {
			var ops op.Ops
			elements.BeginSemantics()
			giode.Frame(layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, 720))}, sc.View())
			router.Frame(&ops)
			return elements.EndSemantics()
		}
		nodes := frame()
		var box image.Rectangle
		for _, n := range nodes {
			if n.Kind == giode.SemanticCheckbox {
				box = n.Bounds
				break
			}
		}
		if box.Empty() {
			t.Fatalf("no checkbox at %d", width)
		}
		p := f32.Pt(float32(box.Min.X+box.Dx()/2), float32(box.Min.Y+box.Dy()/2))
		router.Queue(pointer.Event{Kind: pointer.Move, Position: p}, pointer.Event{Kind: pointer.Press, Position: p, Buttons: pointer.ButtonPrimary})
		frame()
		router.Queue(pointer.Event{Kind: pointer.Release, Position: p})
		frame()
		nodes = frame()
		if sc.detail.open || !slices.Equal(sc.selection.paths, []string{"b.png"}) {
			t.Fatalf("width %d, checkbox %v, selected %v, details %v", width, box, sc.selection.paths, sc.detail.open)
		}
		for _, label := range []string{"Delete", "Use as input", "Clear", "Select all"} {
			if !slices.ContainsFunc(nodes, func(n giode.SemanticNode) bool {
				return n.Label == label && !n.Bounds.Empty() && n.Bounds.Max.X <= width
			}) {
				t.Fatalf("width %d: missing %s", width, label)
			}
		}
		add("c.png")
		frame()
		sc.selectAll()
		if !slices.Equal(sc.selection.paths, []string{"b.png", "c.png", "a.png"}) {
			t.Fatalf("wrong order %v", sc.selection.paths)
		}
		sc.selection.set("c.png", false)
		if err := h.Remove("a.png"); err != nil {
			t.Fatal(err)
		}
		frame()
		if !slices.Equal(sc.selection.paths, []string{"b.png"}) {
			t.Fatal(sc.selection.paths)
		}
		sc.filter.SetSelected(1)
		frame()
		if len(sc.selection.paths) != 0 {
			t.Fatal("hidden selection retained after changing filter")
		}
	}
}
