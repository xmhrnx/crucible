package queue

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// finishedRow is a job that ended: done, failed or canceled.
func finishedRow(s *store.Store, j *jobs.Job) giode.Element {
	color := giode.Color(theme.Success)
	switch j.Status {
	case jobs.Failed:
		color = theme.Danger
	case jobs.Canceled:
		color = theme.Warning
	}
	detail := summary(j) + " · " + j.Finished.Sub(j.Started).Round(100e6).String()
	if j.Err != "" {
		detail = j.Err
	}
	return components.Clickable("finished", j.ID, func(giode.ClickEvent) {
		if len(j.Outputs) > 0 {
			s.Select(j.ManifestPath)
			s.Viewing = j.Outputs[0].Path
			s.Go(store.ScreenRun)
		}
	}, func(ps giode.PressState) giode.Element {
		bg := giode.Color("transparent")
		if ps.Hovered {
			bg = theme.Hover
		}
		return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
			Padding: giode.SymmetricInset(10, 8), BorderRadius: theme.RadiusMD, Background: bg},
			jobThumb(s, j, 40),
			giode.Stack(giode.Styles{FlexGrow: 1, Gap: 3},
				giode.Text(j.Manifest.Name+" · "+prompt(j), giode.Styles{FontSize: theme.SizeSM, Color: theme.Text, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
				giode.Text(detail, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 2, TextOverflow: giode.TextOverflowEllipsis})),
			components.Badge(j.Status.String(), color))
	})
}
