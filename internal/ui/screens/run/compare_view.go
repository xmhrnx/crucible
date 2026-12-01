package run

import (
	"image"

	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// compareView shows before and after on top of each other with a handle
// the user drags to reveal one or the other.
type compareView struct {
	split float32 // 0..1 of the image width
	width float32 // last canvas width, dp
	rect  components.Rect
	press *giode.PressableElement

	before, after image.Image
}

func newCompareView() *compareView {
	c := &compareView{split: 0.5}
	c.press = giode.Pressable(func(giode.PressState) giode.Element { return c.canvas() }).
		DragThreshold(0).
		OnPress(func(e giode.ClickEvent) { c.moveTo(e.PositionDp.X) }).
		OnDragMove(func(e giode.DragEvent) { c.moveTo(e.PositionDp.X) })
	c.press.Styles(giode.Styles{Width: -1, Height: -1, Cursor: giode.CursorColResize})
	return c
}

func (c *compareView) moveTo(x float32) {
	if c.rect.W <= 0 {
		return
	}
	c.split = min(max((x-c.rect.X)/c.rect.W, 0), 1)
}

func (c *compareView) canvas() giode.Element {
	return giode.Canvas(giode.Styles{Width: -1, Height: -1}, func(p *giode.Painter) {
		if c.after == nil {
			return
		}
		b := c.after.Bounds()
		r := components.FitRect(b.Dx(), b.Dy(), p.Width(), p.Height()-8)
		c.rect = r
		components.Checker(p, r)
		x := r.X + r.W*c.split
		if c.before != nil {
			left := p.Path()
			left.MoveTo(r.X, r.Y)
			left.LineTo(x, r.Y)
			left.LineTo(x, r.Y+r.H)
			left.LineTo(r.X, r.Y+r.H)
			left.Close()
			// The source keeps its shape: scaled to cover the result's
			// frame and centered, the frame cropping the rest, as the
			// engine crops it to the output's aspect.
			bb := c.before.Bounds()
			sc := max(r.W/float32(bb.Dx()), r.H/float32(bb.Dy()))
			bw, bh := float32(bb.Dx())*sc, float32(bb.Dy())*sc
			left.FillImage(c.before, r.X+(r.W-bw)/2, r.Y+(r.H-bh)/2, bw, bh)
		}
		right := p.Path()
		right.MoveTo(x, r.Y)
		right.LineTo(r.X+r.W, r.Y)
		right.LineTo(r.X+r.W, r.Y+r.H)
		right.LineTo(x, r.Y+r.H)
		right.Close()
		right.FillImage(c.after, r.X, r.Y, r.W, r.H)
		p.Line(x, r.Y, x, r.Y+r.H, 2, "#ffffff")
		cy := r.Y + r.H/2
		p.Circle(x, cy, 15, "#ffffff")
		p.Circle(x, cy, 13, theme.Primary)
		for _, dir := range []float32{-1, 1} {
			tri := p.Path()
			tri.MoveTo(x+dir*3, cy-4)
			tri.LineTo(x+dir*8, cy)
			tri.LineTo(x+dir*3, cy+4)
			tri.Close()
			tri.Fill("#ffffff")
		}
		tag := func(tx float32, s string, anchor giode.TextAnchor) {
			w, h := p.MeasureText(s, giode.Styles{FontSize: 11, FontWeight: giode.FontWeightSemiBold})
			bx := tx
			if anchor == giode.TextAnchorRight {
				bx = tx - w - 16
			}
			p.Rect(bx, r.Y+10, w+16, h+8, 6, "#000000b0")
			p.Text(bx+8, r.Y+14+h/2, s, giode.TextAnchorLeft, giode.Styles{FontSize: 11, FontWeight: giode.FontWeightSemiBold, Color: "#ffffff"})
		}
		if c.before != nil {
			tag(r.X+10, "BEFORE", giode.TextAnchorLeft)
		}
		tag(r.X+r.W-10, "AFTER", giode.TextAnchorRight)
	})
}

// View lays the compare out for a before/after pair.
func (c *compareView) View(before, after image.Image) giode.Element {
	c.before, c.after = before, after
	return c.press
}
