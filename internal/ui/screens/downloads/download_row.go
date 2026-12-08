package downloads

import (
	"fmt"
	"path/filepath"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/download"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// downloadRow is one file in the list with its progress and actions.
type downloadRow struct {
	s      *store.Store
	t      *download.Task
	pause  *components.IconAction
	cancel *components.IconAction
	reveal *components.IconAction
}

func newDownloadRow(s *store.Store, t *download.Task) *downloadRow {
	r := &downloadRow{s: s, t: t}
	r.pause = components.NewIconAction("pause", "Pause", func() {
		if r.t.Active() {
			s.Downloads.Pause(r.t)
		} else {
			s.Downloads.Resume(r.t)
		}
	})
	r.cancel = components.NewIconAction("x", "Cancel and delete the partial file", func() { s.Downloads.Cancel(r.t) }).Danger()
	r.reveal = components.NewIconAction("external", store.RevealLabel(), func() { s.Error(store.Reveal(r.t.Dest)) })
	return r
}

// View lays the row out.
func (r *downloadRow) View() giode.Element {
	t := r.t
	frac := 0.0
	if t.Total > 0 {
		frac = float64(t.Done) / float64(t.Total)
	}
	actions := []giode.Element{}
	switch t.State {
	case download.Queued, download.Running, download.Verifying:
		r.pause.SetIcon("pause")
		r.pause.SetTip("Pause")
		actions = append(actions, r.pause.View(false), r.cancel.View(false))
	case download.Paused, download.Failed, download.Canceled:
		r.pause.SetIcon("play")
		r.pause.SetTip(map[bool]string{true: "Retry", false: "Resume"}[t.State != download.Paused])
		actions = append(actions, r.pause.View(false))
		if t.State != download.Canceled {
			actions = append(actions, r.cancel.View(false))
		}
	case download.Done:
		actions = append(actions, r.reveal.View(false))
	}
	head := giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 2},
			giode.Text(filepath.Base(t.Dest), giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: theme.Text, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
			giode.Text(t.Label, giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis})),
		giode.Text(status(t), giode.Styles{FontSize: theme.SizeXS, Color: statusColor(t)}),
		giode.Row(giode.Styles{Gap: 2}, actions...))
	kids := []giode.Element{head}
	if t.State != download.Done {
		kids = append(kids, components.ProgressBar(frac, 4))
	}
	if t.Err != nil {
		kids = append(kids, giode.Text(t.Err.Error(), giode.Styles{FontSize: theme.SizeXS, Color: theme.Danger}))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 8, Padding: giode.UniformInset(12), Background: theme.Raised,
		BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1}, kids...)
}

func status(t *download.Task) string {
	switch t.State {
	case download.Running:
		s := fmt.Sprintf("%s of %s", store.FormatBytes(t.Done), store.FormatBytes(t.Total))
		if t.Speed > 0 {
			s += fmt.Sprintf(" · %s/s · %s left", store.FormatBytes(int64(t.Speed)), store.FormatDuration(t.ETA()))
		}
		return s
	case download.Done:
		return store.FormatBytes(t.Total) + " · done"
	case download.Paused:
		return fmt.Sprintf("Paused at %s of %s", store.FormatBytes(t.Done), store.FormatBytes(t.Total))
	}
	return t.State.String()
}

func statusColor(t *download.Task) giode.Color {
	switch t.State {
	case download.Done:
		return theme.Success
	case download.Failed:
		return theme.Danger
	case download.Paused, download.Canceled:
		return theme.Warning
	}
	return theme.Muted
}
