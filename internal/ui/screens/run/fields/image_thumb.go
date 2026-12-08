package fields

import (
	"path/filepath"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// imageThumb is a small square preview of an input image with a remove
// button on hover and its file name under it.
func imageThumb(s *store.Store, path string, index int, onRemove func()) giode.Element {
	img := s.Images.Thumb(path, 256)
	return components.Clickable("imgthumb", path, func(giode.ClickEvent) { onRemove() }, func(ps giode.PressState) giode.Element {
		overlay := components.Hidden()
		if ps.Hovered {
			overlay = giode.Box(giode.Styles{Position: giode.PositionAbsolute, Top: 4, Right: 4, Width: 20, Height: 20, BorderRadius: 99,
				Background: "#000000cc", Align: giode.AlignCenter, Justify: giode.JustifyCenter},
				theme.Icon("x", 12, "#ffffff"))
		}
		badge := giode.Box(giode.Styles{Position: giode.PositionAbsolute, Top: 4, Left: 4, Padding: giode.SymmetricInset(5, 1),
			BorderRadius: 4, Background: "#000000aa"},
			giode.Text(itoa(index+1), giode.Styles{FontSize: theme.SizeXS, Color: "#ffffff", FontWeight: giode.FontWeightSemiBold}))
		return giode.Stack(giode.Styles{Width: 84, Gap: 4},
			giode.Box(giode.Styles{Width: 84, Height: 84, BorderRadius: theme.RadiusMD, Overflow: giode.OverflowHidden,
				Background: theme.Sunken, BorderColor: theme.Border, BorderWidth: 1},
				components.ImageFrame(img, img == nil), badge, overlay),
			giode.Text(filepath.Base(path), giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis, MaxWidth: 84}),
		)
	})
}
