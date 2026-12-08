package run

import (
	"fmt"
	"image"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/maskpaint"
	"crucible/internal/ui/theme"
)

// maskPainter paints the inpainting mask over the input image with a
// brush or an eraser.
type maskPainter struct {
	tools   *maskToolbar
	press   *giode.PressableElement
	overlay maskOverlay

	mask *maskpaint.Mask
	img  image.Image
	rect components.Rect
	rev  int
}

func newMaskPainter() *maskPainter {
	m := &maskPainter{}
	m.tools = newMaskToolbar(m)
	m.press = giode.Pressable(func(giode.PressState) giode.Element { return m.canvas() }).
		DragThreshold(0).
		OnPress(func(e giode.ClickEvent) { m.begin(e.PositionDp.X, e.PositionDp.Y) }).
		OnDragMove(func(e giode.DragEvent) { m.extend(e.PositionDp.X, e.PositionDp.Y) }).
		OnDragEnd(func(giode.DragEvent) { m.rev++ })
	m.press.Styles(giode.Styles{Width: -1, Height: -1, Cursor: giode.CursorCrosshair})
	return m
}

func (m *maskPainter) toImage(x, y float32) (maskpaint.Point, bool) {
	r := m.rect
	if r.W <= 0 || r.H <= 0 {
		return maskpaint.Point{}, false
	}
	return maskpaint.Point{X: (x - r.X) / r.W, Y: (y - r.Y) / r.H}, true
}

func (m *maskPainter) begin(x, y float32) {
	pt, ok := m.toImage(x, y)
	if !ok || m.mask == nil {
		return
	}
	m.mask.Strokes = append(m.mask.Strokes, maskpaint.Stroke{
		Points: []maskpaint.Point{pt}, Radius: m.tools.radius(), Erase: m.tools.erasing(),
	})
	m.rev++
}

func (m *maskPainter) extend(x, y float32) {
	pt, ok := m.toImage(x, y)
	if !ok || m.mask == nil || len(m.mask.Strokes) == 0 {
		return
	}
	s := &m.mask.Strokes[len(m.mask.Strokes)-1]
	s.Points = append(s.Points, pt)
	m.rev++
}

func (m *maskPainter) canvas() giode.Element {
	return giode.Canvas(giode.Styles{Width: -1, Height: -1}, func(p *giode.Painter) {
		if m.img == nil {
			return
		}
		b := m.img.Bounds()
		r := components.FitRect(b.Dx(), b.Dy(), p.Width(), p.Height())
		m.rect = r
		components.Checker(p, r)
		p.Image(m.img, r.X, r.Y, r.W, r.H)
		if m.mask == nil {
			return
		}
		sig := fmt.Sprint(m.rev, len(m.mask.Strokes), m.mask.Invert, m.mask.Imported != nil)
		p.Image(m.overlay.image(m.mask, sig, r.W/r.H), r.X, r.Y, r.W, r.H)
		p.Rect(r.X, r.Y, r.W, 1, 0, theme.Accent)
		p.Rect(r.X, r.Y+r.H-1, r.W, 1, 0, theme.Accent)
		p.Rect(r.X, r.Y, 1, r.H, 0, theme.Accent)
		p.Rect(r.X+r.W-1, r.Y, 1, r.H, 0, theme.Accent)
	})
}

// View lays the painter out for a mask on an image.
func (m *maskPainter) View(mask *maskpaint.Mask, img image.Image) giode.Element {
	if mask != m.mask {
		m.rev++
	}
	m.mask, m.img = mask, img
	if img == nil {
		return components.EmptyState("brush", "Add an input image first", "The mask is painted on the first input image.", nil)
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1, Gap: theme.Gap3},
		m.tools.View(mask),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, m.press))
}
