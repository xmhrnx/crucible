package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// EmptyState fills a pane with an icon, a title, a line of help and an
// optional action.
func EmptyState(icon, title, body string, action giode.Element) giode.Element {
	kids := []giode.Element{
		giode.Box(giode.Styles{Width: 56, Height: 56, BorderRadius: 16, Background: theme.PrimarySoft,
			Align: giode.AlignCenter, Justify: giode.JustifyCenter}, theme.Icon(icon, 26, theme.Primary)),
		giode.Text(title, giode.Styles{FontSize: theme.SizeLG, FontWeight: giode.FontWeightSemiBold, Color: theme.Text}),
		giode.Text(body, giode.Styles{FontSize: theme.SizeBase, Color: theme.Muted, TextAlign: giode.TextAlignCenter, MaxWidth: 360}),
	}
	if action != nil {
		kids = append(kids, giode.Box(giode.Styles{Margin: giode.Inset{Top: 6}}, action))
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1, Align: giode.AlignCenter, Justify: giode.JustifyCenter, Gap: 10}, kids...)
}
