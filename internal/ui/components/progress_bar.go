package components

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"
)

// ProgressBar is a rounded bar filled with the accent gradient. fraction
// is 0..1; height in dp.
func ProgressBar(fraction float64, height float32) giode.Element {
	f := float32(min(max(fraction, 0), 1))
	return giode.Canvas(giode.Styles{Width: -1, Height: properties.Height(height)}, func(p *giode.Painter) {
		w := p.Width()
		r := height / 2
		p.Rect(0, 0, w, height, r, "theme.sunken")
		if f <= 0 {
			return
		}
		fw := max(w*f, height)
		path := p.Path()
		path.MoveTo(r, 0)
		path.LineTo(fw-r, 0)
		path.ArcAround(fw-r, r, r, 0, 180)
		path.LineTo(r, height)
		path.ArcAround(r, r, r, 180, 180)
		path.Close()
		path.FillGradient(giode.NewLinearGradient(0, 0, w, 0,
			giode.ColorStop{Offset: 0, Color: "theme.primary"},
			giode.ColorStop{Offset: 1, Color: "theme.accent"}))
	})
}
