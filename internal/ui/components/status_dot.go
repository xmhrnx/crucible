package components

import (
	"github.com/xmhrnx/giode/v2"
)

// StatusDot is a small filled circle with a soft halo.
func StatusDot(color giode.Color) giode.Element {
	return giode.Box(giode.Styles{Width: 10, Height: 10, BorderRadius: 99, Background: giode.Mix(color, "theme.surface", 0.3),
		Align: giode.AlignCenter, Justify: giode.JustifyCenter},
		giode.Box(giode.Styles{Width: 6, Height: 6, BorderRadius: 99, Background: color}))
}
