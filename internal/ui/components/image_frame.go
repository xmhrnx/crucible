package components

import (
	"image"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// ImageFrame draws an image fitted into the available box over a subtle
// checkerboard, or a spinner while it loads.
func ImageFrame(img image.Image, loading bool) giode.Element {
	return giode.Canvas(giode.Styles{Width: -1, Height: -1}, func(p *giode.Painter) {
		w, h := p.Width(), p.Height()
		if img == nil {
			if loading {
				p.Arc(w/2, h/2, 14, 3, 0, 270, theme.Primary)
			}
			return
		}
		r := FitRect(img.Bounds().Dx(), img.Bounds().Dy(), w, h)
		Checker(p, r)
		p.Image(img, r.X, r.Y, r.W, r.H)
	})
}

// Rect is a rectangle in dp.
type Rect struct{ X, Y, W, H float32 }

// FitRect centers an iw×ih image inside w×h, scaled to fit.
func FitRect(iw, ih int, w, h float32) Rect {
	if iw == 0 || ih == 0 {
		return Rect{}
	}
	s := min(w/float32(iw), h/float32(ih))
	rw, rh := float32(iw)*s, float32(ih)*s
	return Rect{(w - rw) / 2, (h - rh) / 2, rw, rh}
}

// Checker paints a transparency checkerboard over r.
func Checker(p *giode.Painter, r Rect) {
	p.Rect(r.X, r.Y, r.W, r.H, 0, theme.Sunken)
	const cell = 12
	for y := float32(0); y < r.H; y += cell {
		for x := float32(0); x < r.W; x += cell {
			if (int(x/cell)+int(y/cell))%2 == 0 {
				p.Rect(r.X+x, r.Y+y, min(cell, r.W-x), min(cell, r.H-y), 0, theme.Checker)
			}
		}
	}
}
