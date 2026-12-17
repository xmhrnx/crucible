package editor

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"
)

func TestInputDrag(t *testing.T) {
	sc := testEditor(t)
	layoutEditor(sc, editorWidth)
	sc.form.sections.Choose(inputs)
	d := sc.cur
	first, second := d.M.Inputs[0].ID, d.M.Inputs[1].ID
	var router input.Router
	now := time.Now()
	frame := func() []giode.SemanticNode {
		now = now.Add(time.Second / 60)
		var ops op.Ops
		elements.BeginSemantics()
		giode.Frame(layout.Context{
			Ops: &ops, Now: now, Source: router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(editorWidth, 760)),
		}, sc.View())
		router.Frame(&ops)
		var handles []giode.SemanticNode
		for _, n := range elements.EndSemantics() {
			if strings.HasPrefix(n.Label, "Reorder ") {
				handles = append(handles, n)
			}
		}
		return handles
	}
	grips := frame()
	if len(grips) < 3 {
		t.Fatalf("want at least three handles, got %d", len(grips))
	}
	center := func(r image.Rectangle) f32.Point {
		return f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	}
	start := center(grips[0].Bounds)
	end := center(grips[1].Bounds)
	end.Y += 12
	router.Queue(pointer.Event{Kind: pointer.Move, Position: start}, pointer.Event{Kind: pointer.Press, Position: start, Buttons: pointer.ButtonPrimary})
	frame()
	for _, pos := range []f32.Point{start.Add(f32.Pt(0, 10)), end} {
		router.Queue(pointer.Event{Kind: pointer.Move, Position: pos, Buttons: pointer.ButtonPrimary})
		frame()
		frame()
	}
	router.Queue(pointer.Event{Kind: pointer.Release, Position: end})
	frame()
	grips = frame()
	if d.M.Inputs[0].ID != second || d.M.Inputs[1].ID != first || d.openInputs()[0] || d.openInputs()[1] {
		t.Fatalf("drag %v to %v got %s, %s, expanded %v", start, end, d.M.Inputs[0].ID, d.M.Inputs[1].ID, d.expanded)
	}

	// Pick the item up again with the keyboard. Escape should cancel.
	press := func(name key.Name) {
		router.Queue(key.Event{Name: name, State: key.Press})
		frame()
		frame()
	}
	router.Source().Execute(key.FocusCmd{Tag: grips[1].Target})
	frame()
	press(key.NameSpace)
	press(key.NameUpArrow)
	press(key.NameEscape)
	if d.M.Inputs[0].ID != second {
		t.Fatal("cancel changed the order")
	}
	press(key.NameSpace)
	press(key.NameUpArrow)
	press(key.NameReturn)
	if d.M.Inputs[0].ID != first || d.M.Inputs[1].ID != second {
		t.Fatal("keyboard did not restore the order")
	}
}
