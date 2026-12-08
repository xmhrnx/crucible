package queue

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Screen is the Queue screen.
type Screen struct {
	s      *store.Store
	scroll *giode.ScrollElement
	pause  *giode.ButtonElement
	clear  *giode.ButtonElement
	cancel *giode.ButtonElement
}

// New builds the screen.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s}
	sc.pause = components.NewButton(components.ButtonSecondary, "Pause queue", "pause", func() { s.Runner.SetPaused(!s.Runner.Paused) })
	sc.clear = components.NewButton(components.ButtonGhost, "Clear", "trash", func() { giode.AfterLayout(s.Runner.ClearQueue) })
	sc.cancel = components.NewButton(components.ButtonOutline, "Cancel", "stop", s.Runner.Cancel)
	sc.scroll = giode.Scroll(sc.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return sc
}

func (sc *Screen) content() giode.Element {
	r := sc.s.Runner
	kids := []giode.Element{currentJobCard(sc.s, sc.cancel)}
	pending := []giode.Element{}
	for i, j := range r.Queue {
		row := giode.Keyed("queuerow", j.ID, func() *queueRow { return newQueueRow(sc.s, j.ID) })
		pending = append(pending, row.View(j, i, len(r.Queue)))
	}
	if len(pending) == 0 {
		pending = append(pending, giode.Text("Nothing waiting. Use Queue on the Create screen to line up jobs.", theme.Caption()))
	}
	kids = append(kids, components.Section(fmt.Sprintf("Up next · %d", len(r.Queue)), nil, pending...))
	if len(r.Recent) > 0 {
		done := []giode.Element{}
		for i, j := range r.Recent {
			if i >= 20 {
				break
			}
			done = append(done, finishedRow(sc.s, j))
		}
		kids = append(kids, components.Section("Finished this session", nil, done...))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap4, Padding: giode.Inset{Right: 24, Bottom: 24, Left: 24}, MaxWidth: 980}, kids...)
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	r := sc.s.Runner
	if r.Paused {
		sc.pause.Label("Resume queue")
		sc.pause.Icon(theme.Icon("play", 15, theme.Text))
	} else {
		sc.pause.Label("Pause queue")
		sc.pause.Icon(theme.Icon("pause", 15, theme.Text))
	}
	sub := fmt.Sprintf("%d pending", len(r.Queue))
	if r.Paused {
		sub += " · paused"
	}
	sc.clear.Disabled(len(r.Queue) == 0)
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("Queue", sub, sc.clear, sc.pause),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, sc.scroll))
}
