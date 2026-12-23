package fields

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

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

func TestReplaceReferenceKeepsSlots(t *testing.T) {
	original := []string{"a.png", "b.png", "a.png"}
	form := &store.Form{Values: jobs.Values{"refs": jobs.ImageValue{Mode: engine.ModeMultiRef, Paths: original}}}
	s := &store.Store{Toasts: giode.Toaster()}
	f := &imageField{c: Ctx{S: s, F: form, In: manifest.Input{ID: "refs", MaxRefs: 3}}}
	f.replaceReference(0, "new.png")
	if !slices.Equal(original, []string{"a.png", "b.png", "a.png"}) {
		t.Fatal("mutated previously submitted inputs")
	}
	f.addPaths([]string{"overflow.png"})
	f.replaceReference(1, "")
	f.replaceReference(1, "bad.mp4")
	f.replaceReference(3, "extra.jpg")
	if got := f.value().Paths; !slices.Equal(got, []string{"new.png", "b.png", "a.png"}) {
		t.Fatalf("shifted references at the limit: %v", got)
	}
	f.replaceReference(1, "second.webp")
	if got := f.value().Paths; !slices.Equal(got, []string{"new.png", "second.webp", "a.png"}) {
		t.Fatalf("middle slot: %v", got)
	}
	f.clearImages()
	f.replaceReference(0, "late.png")
	if len(f.value().Paths) > 0 {
		t.Fatal("late picker result repopulated a cleared field")
	}
}

func TestReferenceControls(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	if err := theme.RegisterIcons(); err != nil {
		t.Fatal(err)
	}
	s := &store.Store{Images: store.NewImageCache(func(func()) {}, 4)}
	form := &store.Form{Values: jobs.Values{"refs": jobs.ImageValue{Mode: engine.ModeMultiRef, Paths: []string{"a.png", "a.png"}}}}
	f := &imageField{c: Ctx{S: s, F: form, In: manifest.Input{ID: "refs", MaxRefs: 2}}}
	var router input.Router
	frame := func() map[string]image.Rectangle {
		var ops op.Ops
		elements.BeginSemantics()
		giode.Frame(layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(84, 104))}, imageThumb(f, "a.png", 1))
		router.Frame(&ops)
		controls := map[string]image.Rectangle{}
		for _, n := range elements.EndSemantics() {
			controls[n.Label] = n.Bounds
		}
		return controls
	}
	controls := frame()
	x := controls["Remove reference 2"]
	if x.Empty() || controls["Replace reference 2"].Empty() {
		t.Fatalf("missing reference controls: %v", controls)
	}
	pos := f32.Pt(float32(x.Min.X+x.Max.X)/2, float32(x.Min.Y+x.Max.Y)/2)
	router.Queue(pointer.Event{Kind: pointer.Move, Position: pos}, pointer.Event{Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary})
	frame()
	router.Queue(pointer.Event{Kind: pointer.Release, Position: pos})
	frame()
	if len(f.value().Paths) != 1 {
		t.Fatal("remove action did not remove exactly one reference")
	}
}
