package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// Section is a titled card. trailing (may be nil) sits at the right of the
// title row.
func Section(title string, trailing giode.Element, children ...giode.Element) giode.Element {
	head := []giode.Element{giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(title, theme.Overline()))}
	if trailing != nil {
		head = append(head, trailing)
	}
	kids := append([]giode.Element{giode.Row(giode.Styles{Align: giode.AlignCenter, Width: -1, Wrap: giode.WrapNoWrap}, head...)}, children...)
	return giode.Box(theme.Card().With(giode.Styles{Width: -1}), kids...)
}
