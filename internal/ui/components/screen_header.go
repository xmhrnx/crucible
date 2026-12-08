package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// ScreenHeader is a page title, a subtitle and actions on the right.
func ScreenHeader(title, subtitle string, actions ...giode.Element) giode.Element {
	text := []giode.Element{giode.Text(title, theme.Title())}
	if subtitle != "" {
		text = append(text, giode.Text(subtitle, theme.Caption()))
	}
	return giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Gap: theme.Gap3, Wrap: giode.WrapNoWrap,
		Padding: giode.Inset{Top: 20, Right: 24, Bottom: 16, Left: 24}},
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 3}, text...),
		giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap}, actions...),
	)
}
