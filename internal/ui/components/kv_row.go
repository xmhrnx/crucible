package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// KVRow is a label on the left and a value on the right.
func KVRow(label, value string) giode.Element {
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Wrap: giode.WrapNoWrap, Align: giode.AlignStart},
		giode.Box(giode.Styles{Width: 130}, giode.Text(label, theme.Caption())),
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(value, giode.Styles{FontSize: theme.SizeSM, Color: theme.Text}).Selectable(label+value)),
	)
}
