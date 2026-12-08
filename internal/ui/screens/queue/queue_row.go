package queue

import (
	"fmt"
	"strconv"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// queueRow is one pending job with move, pause and remove actions.
type queueRow struct {
	s      *store.Store
	id     string
	up     *components.IconAction
	down   *components.IconAction
	pause  *components.IconAction
	remove *components.IconAction
}

func newQueueRow(s *store.Store, id string) *queueRow {
	r := &queueRow{s: s, id: id}
	r.up = components.NewIconAction("arrow-up", "Move up", func() { giode.AfterLayout(func() { s.Runner.Move(id, -1) }) })
	r.down = components.NewIconAction("arrow-down", "Move down", func() { giode.AfterLayout(func() { s.Runner.Move(id, 1) }) })
	r.pause = components.NewIconAction("pause", "Hold this job", func() { s.Runner.TogglePause(id) })
	r.remove = components.NewIconAction("x", "Remove from queue", func() { giode.AfterLayout(func() { s.Runner.Remove(id) }) }).Danger()
	return r
}

func (r *queueRow) View(j *jobs.Job, index, total int) giode.Element {
	if j.Paused {
		r.pause.SetIcon("play")
		r.pause.SetTip("Release this job")
	} else {
		r.pause.SetIcon("pause")
		r.pause.SetTip("Hold this job")
	}
	opacity := properties.Opacity(1)
	if j.Paused {
		opacity = 0.55
	}
	tags := []giode.Element{components.ArchBadge(j.Manifest.Architecture)}
	if j.GroupSize > 1 {
		tags = append(tags, components.Badge(fmt.Sprintf("batch %d/%d", j.GroupIndex+1, j.GroupSize), theme.Info))
	}
	if j.Paused {
		tags = append(tags, components.Badge("held", theme.Warning))
	}
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap,
		Padding: giode.UniformInset(10), Background: theme.Surface, BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1},
		giode.Box(giode.Styles{Width: 26}, giode.Text(strconv.Itoa(index+1), giode.Styles{FontSize: theme.SizeSM, Color: theme.Subtle, TextAlign: giode.TextAlignCenter})),
		giode.Box(giode.Styles{Opacity: opacity}, jobThumb(r.s, j, 52)),
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 4, Opacity: opacity},
			giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter},
				append([]giode.Element{giode.Text(j.Manifest.Name+" · "+j.InputName, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightMedium, Color: theme.Text})}, tags...)...),
			giode.Text(prompt(j), giode.Styles{FontSize: theme.SizeSM, Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
			giode.Text(summary(j), giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})),
		components.If(index > 0, func() giode.Element { return r.up.View(false) }),
		components.If(index < total-1, func() giode.Element { return r.down.View(false) }),
		r.pause.View(j.Paused), r.remove.View(false),
	)
}
