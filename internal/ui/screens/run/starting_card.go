package run

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/theme"
)

// startingCard says why queued work hasn't started: the worker for its
// backend is starting (PyTorch takes a while to import).
func startingCard(r *jobs.Runner) giode.Element {
	msg := r.Notice
	if msg == "" {
		msg = "Starting the engine"
	}
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Padding: giode.UniformInset(12),
		Background: theme.Raised, BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1, Wrap: giode.WrapNoWrap},
		giode.Spinner(giode.Styles{Width: 16, Height: 16, Color: theme.Primary}),
		giode.Text(msg+"…", giode.Styles{FontSize: theme.SizeSM, Color: theme.Text}))
}
