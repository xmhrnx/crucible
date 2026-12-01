package run

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/fit"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// fitCard says whether the model fits this machine at the form's size:
// a quiet line when it does, a warning when it only partly fits or the
// settings may crash.
func fitCard(s *store.Store, f *store.Form) giode.Element {
	r := s.Fit(f)
	hw := s.Machine()
	gpu := hw.GPU
	switch {
	case hw.Accelerator == "cpu":
		gpu = "no GPU"
	case gpu == "":
		gpu = "GPU"
	}
	if hw.VRAM > 0 {
		gpu += " · " + store.FormatBytes(hw.VRAM)
	}
	if r.Worst == fit.OK {
		line := gpu
		if len(r.Notes) > 0 {
			line = r.Notes[0].Title + " · " + r.Notes[0].Detail
		}
		return giode.Row(giode.Styles{Width: -1, Gap: 6, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			theme.Icon("check", 13, theme.Success),
			giode.Text(line, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 2, TextOverflow: giode.TextOverflowEllipsis}))
	}
	var lines []giode.Element
	for _, n := range r.Notes {
		if n.Level == fit.OK {
			continue
		}
		color := giode.Color(theme.Muted)
		switch n.Level {
		case fit.Warning:
			color = theme.Warning
		case fit.Error:
			color = theme.Danger
		}
		lines = append(lines, giode.Stack(giode.Styles{Gap: 2},
			giode.Text(n.Title, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: color}),
			giode.Text(n.Detail, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})))
	}
	title := fmt.Sprintf("On this machine (%s, %s RAM)", gpu, store.FormatBytes(hw.RAM))
	border := giode.Color(theme.Border)
	switch r.Worst {
	case fit.Warning:
		border = theme.Warning
	case fit.Error:
		border = theme.Danger
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 10, Padding: giode.UniformInset(12), Background: theme.Raised,
		BorderRadius: theme.RadiusLG, BorderColor: border, BorderWidth: 1},
		append([]giode.Element{giode.Text(title, theme.Overline())}, lines...)...)
}
