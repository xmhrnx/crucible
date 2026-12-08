package shell

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"

	"crucible/internal/ui/theme"
)

// BrandMark is the app's mark: a crucible of molten metal with a flame
// above it, on a dark tile with an ember glow. It is drawn, not an icon
// file, so it keeps its gradient at any size.
func BrandMark(size float32) giode.Element {
	return giode.Canvas(giode.Styles{Width: properties.Width(size), Height: properties.Height(size)}, func(p *giode.Painter) {
		s := size / 32
		p.Rect(0, 0, size, size, 8*s, "#1b1512")
		p.Layer(giode.LayerStyle{Blur: 4 * s, Opacity: 0.6}, func(p *giode.Painter) {
			p.Circle(16*s, 19.5*s, 7.5*s, theme.Primary)
		})
		bowl := p.Path()
		bowl.MoveTo(6.5*s, 13*s)
		bowl.CubeTo(6.6*s, 20*s, 8.2*s, 27*s, 12*s, 27*s)
		bowl.LineTo(20*s, 27*s)
		bowl.CubeTo(23.8*s, 27*s, 25.4*s, 20*s, 25.5*s, 13*s)
		bowl.Close()
		bowl.FillGradient(giode.NewLinearGradient(0, 13*s, 0, 27*s,
			giode.ColorStop{Offset: 0, Color: theme.Accent},
			giode.ColorStop{Offset: 0.45, Color: theme.Primary},
			giode.ColorStop{Offset: 1, Color: theme.Ember}))
		p.Rect(5*s, 10.8*s, 22*s, 2.5*s, 1.25*s, "#3a2c24")
		p.Rect(8.2*s, 13.3*s, 15.6*s, 1.6*s, 0.8*s, theme.Glow)
		flame := p.Path()
		flame.MoveTo(16*s, 2.5*s)
		flame.CubeTo(19*s, 5.5*s, 20.5*s, 7.5*s, 18.8*s, 9.8*s)
		flame.CubeTo(18*s, 10.8*s, 14*s, 10.8*s, 13.2*s, 9.8*s)
		flame.CubeTo(12*s, 8.3*s, 13*s, 6.8*s, 14.2*s, 6*s)
		flame.CubeTo(14.3*s, 7.3*s, 15*s, 8*s, 15.6*s, 8*s)
		flame.CubeTo(15*s, 6*s, 15.3*s, 4.3*s, 16*s, 2.5*s)
		flame.Close()
		flame.FillGradient(giode.NewLinearGradient(0, 2.5*s, 0, 10.6*s,
			giode.ColorStop{Offset: 0, Color: theme.Glow},
			giode.ColorStop{Offset: 0.35, Color: theme.Accent},
			giode.ColorStop{Offset: 1, Color: theme.Primary}))
	})
}
