package run

import (
	"fmt"
	"time"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// progressCard shows the running job: what it's doing with counts, the
// engine's latest message, how long each phase took, the job and its
// batch, and the time left.
func progressCard(r *jobs.Runner) giode.Element {
	j := r.Current
	if j == nil {
		return components.Hidden()
	}
	stepFrac := 0.0
	switch j.Phase {
	case engine.PhaseLoad:
		if j.LoadTotal > 0 {
			stepFrac = float64(j.LoadDone) / float64(j.LoadTotal)
		}
	case engine.PhaseSample:
		if j.Total > 0 {
			stepFrac = float64(j.Step) / float64(j.Total)
		}
	case engine.PhaseDecode:
		stepFrac = 1
	}
	right := dur(j.PhaseElapsed())
	if j.Reading != nil {
		right = ""
	} else if j.Phase == engine.PhaseSample && j.ETA() > 0 {
		right = "ETA " + dur(j.ETA())
	}
	done, total := groupProgress(r, j)
	rows := []giode.Element{
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Gap: theme.Gap2, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(phaseLabel(j), giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: theme.Text})),
			giode.Text(right, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})),
		components.ProgressBar(stepFrac, 6),
	}
	if j.Activity != "" {
		rows = append(rows, giode.Text(j.Activity, theme.Mono(11).With(giode.Styles{Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis})))
	}
	rows = append(rows,
		progressLine("Job", j.Fraction(), fmt.Sprintf("%s elapsed", dur(time.Since(j.Started)))),
		phaseSummary(j),
	)
	if total > 1 {
		rows = append(rows, progressLine("Batch", (float64(done)+j.Fraction())/float64(total), fmt.Sprintf("%d of %d", done+1, total)))
	}
	if r.Notice != "" {
		rows = append(rows, giode.Text(r.Notice, giode.Styles{FontSize: theme.SizeXS, Color: theme.Warning}))
	}
	rows = append(rows, segmentWarning(j))
	return giode.Stack(giode.Styles{Width: -1, Gap: 8, Padding: giode.UniformInset(12), Background: theme.Raised,
		BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1}, rows...)
}

func progressLine(label string, frac float64, right string) giode.Element {
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
		giode.Box(giode.Styles{Width: 40}, giode.Text(label, giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})),
		giode.Box(giode.Styles{FlexGrow: 1}, components.ProgressBar(frac, 4)),
		giode.Box(giode.Styles{Width: 96}, giode.Text(right, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, TextAlign: giode.TextAlignEnd})),
	)
}

// groupProgress counts finished jobs of the running job's batch and the
// batch size.
func groupProgress(r *jobs.Runner, j *jobs.Job) (done, total int) {
	if j.GroupSize <= 1 {
		return 0, 1
	}
	for _, x := range r.Recent {
		if x.Group == j.Group {
			done++
		}
	}
	return done, j.GroupSize
}
