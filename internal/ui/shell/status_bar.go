package shell

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// StatusBar is the thin bar at the bottom: worker, loaded model, memory
// and an Unload button.
type StatusBar struct {
	s *store.Store
}

// NewStatusBar builds the bar.
func NewStatusBar(s *store.Store) *StatusBar {
	return &StatusBar{s: s}
}

// View lays the bar out.
func (b *StatusBar) View() giode.Element {
	r := b.s.Runner
	model := "no model loaded"
	if r.Loading {
		model = "loading model…"
	} else if r.Loaded != nil {
		model = fmt.Sprintf("%s · loaded in %.1fs", r.Loaded.Name, r.Loaded.LoadTime.Seconds())
	}
	kids := []giode.Element{
		WorkerPill(r),
		sep(),
		theme.Icon("box", 12, theme.Subtle),
		giode.Text(model, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
	}
	if r.Notice != "" {
		kids = append(kids, sep(), giode.Text(r.Notice, giode.Styles{FontSize: theme.SizeXS, Color: theme.Warning}))
	}
	kids = append(kids, components.Spacer(), MemoryMeter(r.Memory))
	if r.Loaded != nil && !r.Busy() {
		kids = append(kids, components.TextLink("statusbar", "unload", "Unload", r.Unload))
	}
	if r.Commit != "" {
		kids = append(kids, sep(), giode.Text("sd.cpp "+short(r.Commit), giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}))
	}
	return giode.Row(giode.Styles{Width: -1, Height: theme.StatusBarH, Gap: 10, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
		Padding: giode.SymmetricInset(14, 0), Background: theme.Sidebar, BorderColor: theme.Border}, kids...)
}

func sep() giode.Element {
	return giode.Box(giode.Styles{Width: 1, Height: 12, Background: theme.Border})
}

func short(s string) string {
	if len(s) > 10 {
		return s[:10]
	}
	return s
}
