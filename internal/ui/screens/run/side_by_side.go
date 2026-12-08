package run

import (
	"image"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// sideBySide shows before and after next to each other.
func sideBySide(before, after image.Image) giode.Element {
	pane := func(label string, img image.Image) giode.Element {
		return giode.Stack(giode.Styles{FlexGrow: 1, Height: -1, Gap: 8},
			giode.Text(label, theme.Overline()),
			giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, components.ImageFrame(img, img == nil)))
	}
	return giode.Row(giode.Styles{Width: -1, Height: -1, Gap: theme.Gap4, Wrap: giode.WrapNoWrap},
		pane("Before", before), pane("After", after))
}
