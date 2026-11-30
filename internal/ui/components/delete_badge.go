package components

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
)

// DeleteBadge is a small round trash button pinned to the top-right
// corner of an image tile. Lay it out inside the tile's box while the tile
// is hovered.
func DeleteBadge(key string, onDelete func()) giode.Element {
	btn := Clickable("deletebadge", key, func(giode.ClickEvent) { giode.AfterLayout(onDelete) }, func(ps giode.PressState) giode.Element {
		bg := giode.Color("#000000b0")
		if ps.Hovered {
			bg = theme.Danger
		}
		return giode.Box(giode.Styles{Width: 26, Height: 26, BorderRadius: 99, Background: bg, Align: giode.AlignCenter, Justify: giode.JustifyCenter},
			theme.Icon("trash", 14, "#ffffff"))
	})
	btn.Label("Delete image")
	return giode.Box(giode.Styles{Position: giode.PositionAbsolute, Top: 6, Right: 6, ZIndex: 2}, btn)
}
