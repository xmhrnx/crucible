// Package wizard is the New manifest dialog: pick an architecture, point
// at the files (or scan a folder), name it, done.
package wizard

import (
	"strings"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// archCard is one architecture choice.
func archCard(c engine.Capability, selected bool, pick func()) giode.Element {
	el := components.Clickable("archcard", c.Key, func(giode.ClickEvent) { pick() }, func(ps giode.PressState) giode.Element {
		border, bg := giode.Color(theme.Border), giode.Color(theme.Raised)
		switch {
		case selected:
			border, bg = theme.Primary, theme.PrimarySoft
		case ps.Hovered:
			border = theme.Subtle
		}
		files := "diffusion model, VAE, " + strings.Join(c.TextEncoders, ", ")
		if c.SingleFile {
			files = "one checkpoint file, or separate parts"
		}
		return giode.Stack(giode.Styles{Width: -1, Gap: 6, Padding: giode.UniformInset(14), BorderRadius: theme.RadiusLG,
			BorderColor: border, BorderWidth: 1, Background: bg},
			giode.Row(giode.Styles{Gap: 8, Align: giode.AlignCenter, Width: -1},
				giode.Box(giode.Styles{Width: 8, Height: 8, BorderRadius: 99, Background: theme.ArchColor(c.Key)}),
				giode.Text(c.Label, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightSemiBold, Color: theme.Text})),
			giode.Text(strings.Join(c.Tasks, " · "), giode.Styles{FontSize: theme.SizeXS, Color: theme.Primary}),
			giode.Text(files, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted}))
	})
	el.Label(c.Label)
	return el
}
