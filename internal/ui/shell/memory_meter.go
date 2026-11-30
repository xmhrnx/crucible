package shell

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/ui/theme"
)

// MemoryMeter is a tiny bar with used / total memory.
func MemoryMeter(m engine.Memory) giode.Element {
	if !m.Known || m.Total == 0 {
		return giode.Text("memory n/a", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})
	}
	f := float32(m.Used) / float32(m.Total)
	color := giode.Color(theme.Primary)
	if f > 0.85 {
		color = theme.Danger
	} else if f > 0.65 {
		color = theme.Warning
	}
	return giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
		theme.Icon("cpu", 12, theme.Subtle),
		giode.Canvas(giode.Styles{Width: 64, Height: 6}, func(p *giode.Painter) {
			p.Rect(0, 0, 64, 6, 3, theme.Border)
			if f > 0 {
				p.Rect(0, 0, max(64*f, 6), 6, 3, color)
			}
		}),
		giode.Text(fmt.Sprintf("%s / %s", Bytes(m.Used), Bytes(m.Total)), giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted}),
	)
}

// Bytes formats a byte count.
func Bytes(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n>>10)
}
