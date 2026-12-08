package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// HelpTip is a small info icon that shows help on hover. Keyed by text.
func HelpTip(text string) giode.Element {
	if text == "" {
		return giode.Box(giode.Styles{Display: giode.DisplayNone})
	}
	return giode.Keyed("helptip", text, func() *giode.TooltipElement {
		return giode.Tooltip(giode.Box(giode.Styles{Cursor: giode.CursorPointer}, theme.Icon("info", 13, theme.Subtle)), text)
	})
}
