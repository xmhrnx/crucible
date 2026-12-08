package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/theme"
)

// IssueLine shows one validation issue with a severity icon.
func IssueLine(is manifest.Issue) giode.Element {
	icon, color := "alert", theme.Danger
	if is.Severity == manifest.Warning {
		icon, color = "info", theme.Warning
	}
	return giode.Row(giode.Styles{Gap: 6, Align: giode.AlignStart, Wrap: giode.WrapNoWrap, Width: -1},
		giode.Box(giode.Styles{Margin: giode.Inset{Top: 1}}, theme.Icon(icon, 13, color)),
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(is.Message, giode.Styles{FontSize: theme.SizeSM, Color: color})),
	)
}
