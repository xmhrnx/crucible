package shell

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// WorkerPill shows the worker's state with a colored dot.
func WorkerPill(r *jobs.Runner) giode.Element {
	color, label := giode.Color(theme.Subtle), "worker stopped"
	switch r.State {
	case jobs.WorkerStarting:
		color, label = theme.Warning, "starting worker…"
	case jobs.WorkerReady:
		color, label = theme.Success, r.Backend+" · "+r.Device
		if r.Busy() {
			color = theme.Primary
		}
	case jobs.WorkerCrashed:
		color, label = theme.Danger, "worker crashed"
	}
	return giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
		components.StatusDot(color),
		giode.Text(label, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis, MaxWidth: 320}),
	)
}
