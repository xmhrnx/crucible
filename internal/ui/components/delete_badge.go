package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// DeleteBadge is a small round trash button pinned to the top-right
// corner of an image tile, drawn while the tile (tileHovered) or the badge
// itself is hovered. It is always laid out: the pointer on the badge takes
// the hover from the tile, so a badge that only existed while the tile was
// hovered would vanish under the pointer before the click landed. An
// undrawn badge can't be clicked unseen; pointing at it draws it.
func DeleteBadge(key string, tileHovered bool, onDelete func()) giode.Element {
	btn := Clickable("deletebadge", key, func(giode.ClickEvent) { giode.AfterLayout(onDelete) }, func(ps giode.PressState) giode.Element {
		if !tileHovered && !ps.Hovered && !ps.Pressed {
			return giode.Box(giode.Styles{Width: 26, Height: 26})
		}
		bg := giode.Color("#000000b0")
		if ps.Hovered || ps.Pressed {
			bg = theme.Danger
		}
		return giode.Box(giode.Styles{Width: 26, Height: 26, BorderRadius: 99, Background: bg, Align: giode.AlignCenter, Justify: giode.JustifyCenter},
			theme.Icon("trash", 14, "#ffffff"))
	})
	btn.Label("Delete image")
	return giode.Box(giode.Styles{Position: giode.PositionAbsolute, Top: 6, Right: 6, ZIndex: 2}, btn)
}
