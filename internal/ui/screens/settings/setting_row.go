// Package settings is the Settings screen.
package settings

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// settingRow is a label and description on the left, a control on the
// right.
func settingRow(title, desc string, control giode.Element) giode.Element {
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap4, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Padding: giode.SymmetricInset(0, 4)},
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 3},
			giode.Text(title, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightMedium, Color: theme.Text}),
			giode.Text(desc, theme.Caption())),
		control)
}
