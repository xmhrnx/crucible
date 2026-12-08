package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// Kbd shows a keyboard shortcut in the platform's notation.
func Kbd(spec string) giode.Element {
	return giode.Box(giode.Styles{Padding: giode.SymmetricInset(5, 1), BorderRadius: 4, BorderColor: theme.Border, BorderWidth: 1},
		giode.Text(giode.FormatShortcut(spec), giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}))
}
