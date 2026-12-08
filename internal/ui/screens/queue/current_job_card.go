package queue

import (
	"fmt"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// currentJobCard is the large card for the running job.
func currentJobCard(s *store.Store, cancel *giode.ButtonElement) giode.Element {
	j := s.Runner.Current
	if j != nil && j.Cancelling {
		cancel.Label("Cancelling…").Disabled(true)
	} else {
		cancel.Label("Cancel").Disabled(false)
	}
	if j == nil {
		return components.Section("Running", nil,
			giode.Row(giode.Styles{Gap: theme.Gap3, Align: giode.AlignCenter},
				theme.Icon("check", 16, theme.Success),
				giode.Text("Idle. Jobs you queue start here.", theme.Caption())))
	}
	phase := map[string]string{engine.PhaseLoad: "Loading model", engine.PhaseEncode: "Encoding prompt",
		engine.PhaseSample: fmt.Sprintf("Step %d of %d", j.Step, j.Total), engine.PhaseDecode: "Decoding"}[j.Phase]
	if phase == "" {
		phase = "Starting"
	}
	return components.Section("Running", cancel,
		giode.Row(giode.Styles{Width: -1, Gap: theme.Gap4, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			jobThumb(s, j, 96),
			giode.Stack(giode.Styles{FlexGrow: 1, Gap: 8},
				giode.Row(giode.Styles{Gap: 8, Align: giode.AlignCenter},
					giode.Text(j.Manifest.Name, giode.Styles{FontSize: theme.SizeMD, FontWeight: giode.FontWeightSemiBold, Color: theme.Text}),
					components.ArchBadge(j.Manifest.Architecture)),
				giode.Text(prompt(j), giode.Styles{FontSize: theme.SizeSM, Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
				components.ProgressBar(j.Fraction(), 6),
				giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3},
					giode.Text(phase, giode.Styles{FontSize: theme.SizeXS, Color: theme.Text}),
					components.Spacer(),
					giode.Text(fmt.Sprintf("%s elapsed · ETA %s", round(time.Since(j.Started)), round(j.ETA())), giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})),
			)))
}

func round(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	return d.Round(100 * time.Millisecond).String()
}
