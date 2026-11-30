package run

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// advancedSection is a collapsible group of fields, closed by default.
type advancedSection struct {
	open bool
}

func (a *advancedSection) View(key string, title string, count int, body func() giode.Element) giode.Element {
	head := components.Clickable("advanced", key, func(giode.ClickEvent) { a.open = !a.open }, func(ps giode.PressState) giode.Element {
		icon := "chevron-right"
		if a.open {
			icon = "chevron-down"
		}
		c := giode.Color(theme.Muted)
		if ps.Hovered {
			c = theme.Text
		}
		return giode.Row(giode.Styles{Width: -1, Gap: 6, Align: giode.AlignCenter, Padding: giode.SymmetricInset(0, 6)},
			theme.Icon(icon, 14, c),
			giode.Text(title, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightSemiBold, Color: c}),
			components.Badge(itoa(count), theme.Subtle))
	})
	if !a.open {
		return head
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap4}, head, body())
}
