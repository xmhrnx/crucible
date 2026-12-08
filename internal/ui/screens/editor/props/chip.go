package props

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

// chip is a toggleable pill.
type chip struct {
	el      *giode.ChipElement
	onClick func()
}

func newChip(label string) *chip {
	c := &chip{}
	c.el = giode.Chip(label, giode.Styles{Background: theme.Sunken, Color: theme.Text, BorderColor: theme.Border}).
		SelectedStyles(giode.Styles{Background: theme.PrimarySoft, Color: theme.Primary}).
		OnClick(func() {
			if c.onClick != nil {
				c.onClick()
			}
		})
	return c
}

func (c *chip) View(on bool, onClick func()) giode.Element {
	c.onClick = onClick
	c.el.Selected(on)
	return c.el
}
