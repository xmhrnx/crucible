package run

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/store"
)

// Screen is the Create screen.
type Screen struct {
	s     *store.Store
	form  *formPanel
	stage *stage
	split *giode.SplitPaneElement
}

// New builds the screen once.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s, form: newFormPanel(s), stage: newStage(s)}
	sc.split = giode.SplitPane(sc.form.View, sc.stage.View).FirstSize(400).MinSizes(340, 360)
	return sc
}

// Submit runs or queues the form (keyboard shortcuts).
func (sc *Screen) Submit(now bool) { sc.form.bar.Submit(now) }

// View lays the screen out.
func (sc *Screen) View() giode.Element { return sc.split }
