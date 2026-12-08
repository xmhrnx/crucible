package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// TextLink is small clickable accent text.
func TextLink(scope, key any, label string, onClick func()) giode.Element {
	return Clickable(scope, key, func(giode.ClickEvent) { onClick() }, func(s giode.PressState) giode.Element {
		c := theme.Primary
		if s.Hovered {
			c = theme.Accent
		}
		return giode.Text(label, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: c})
	})
}
