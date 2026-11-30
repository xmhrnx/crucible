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

// progressCard shows the running job: phase, step progress, the job and
// its batch, and the time left.
func progressCard(r *jobs.Runner) giode.Element {
	j := r.Current
	if j == nil {
		return components.Hidden()
	}
	phase := "Starting…"
	stepFrac := 0.0
	switch j.Phase {
	case engine.PhaseLoad:
		phase = "Loading model"
		if j.LoadComponent != "" {
			phase += " · " + j.LoadComponent
		}
		if j.LoadTotal > 0 {
			stepFrac = float64(j.LoadDone) / float64(j.LoadTotal)
		}
	case engine.PhaseEncode:
		phase = "Encoding prompt"
	case engine.PhaseSample:
		phase = fmt.Sprintf("Sampling · step %d of %d", j.Step, j.Total)
		if j.Total > 0 {
			stepFrac = float64(j.Step) / float64(j.Total)
		}
	case engine.PhaseDecode:
		phase, stepFrac = "Decoding image", 1
	}
	if b := j.Params.BatchCount; b > 1 {
		phase += fmt.Sprintf(" · image %d of %d", min(len(j.Outputs)+1, b), b)
	}
	done, total := groupProgress(r, j)
	rows := []giode.Element{
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Gap: theme.Gap2, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(phase, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: theme.Text})),
			giode.Text("ETA "+dur(j.ETA()), giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})),
		components.ProgressBar(stepFrac, 6),
		progressLine("Job", j.Fraction(), fmt.Sprintf("%s elapsed", dur(time.Since(j.Started)))),
	}
	if total > 1 {
		rows = append(rows, progressLine("Batch", (float64(done)+j.Fraction())/float64(total), fmt.Sprintf("%d of %d", done+1, total)))
	}
	if r.Notice != "" {
		rows = append(rows, giode.Text(r.Notice, giode.Styles{FontSize: theme.SizeXS, Color: theme.Warning}))
	}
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
