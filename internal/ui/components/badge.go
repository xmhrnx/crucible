// Package components holds the app's reusable UI pieces, one per file.
package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// Badge is a small tinted pill with text in the given color.
func Badge(text string, color giode.Color) giode.Element {
	return giode.Box(giode.Styles{
		Padding:      giode.SymmetricInset(7, 2),
		Background:   giode.Mix(color, theme.Surface, 0.16),
		BorderRadius: 99,
	}, giode.Text(text, giode.Styles{FontSize: theme.SizeXS, FontWeight: giode.FontWeightSemiBold, Color: color}))
}
