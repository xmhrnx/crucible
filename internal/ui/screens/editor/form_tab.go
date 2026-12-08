package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// formTab is the form view of the draft.
type formTab struct {
	s         *store.Store
	draft     *Draft
	scroll    *giode.ScrollElement
	addLoRA   *giode.ButtonElement
	addFixed  *giode.ButtonElement
	addPreset *giode.ButtonElement
	addInput  *giode.ButtonElement
	inputMenu *giode.MenuElement
	addTrig   giode.Element
	open      map[string]bool
}

func newFormTab(s *store.Store) *formTab {
	t := &formTab{s: s, open: map[string]bool{}}
	t.addLoRA = components.NewButton(components.ButtonGhost, "Add LoRA", "plus", func() { addLoRA(s, t.draft) })
	t.addFixed = components.NewButton(components.ButtonGhost, "Add", "plus", func() { addFixed(t.draft) })
	t.addPreset = components.NewButton(components.ButtonGhost, "Add preset", "plus", func() { addPreset(t.draft) })
	t.addInput = components.NewButton(components.ButtonGhost, "Add input", "plus", func() {})
	t.inputMenu = giode.Menu()
	for _, typ := range manifest.InputTypes {
		t.inputMenu.Item(typ, func() {
			in := newInput(t.draft, typ)
			t.draft.M.Inputs = append(t.draft.M.Inputs, in)
			t.open[in.ID] = true
			t.draft.Structural()
		})
	}
	t.addTrig = t.inputMenu.Trigger(t.addInput)
	t.scroll = giode.Scroll(t.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return t
}

func (t *formTab) content() giode.Element {
	d := t.draft
	if d == nil || d.M == nil {
		return components.Hidden()
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap4, Padding: giode.Inset{Right: 8, Bottom: 24}},
		generalSection(d),
		componentsSection(t.s, d),
		lorasSection(t.s, d, t.addLoRA),
		engineSection(d),
		inputsSection(d, t.open, giode.Row(giode.Styles{}, t.addTrig, t.inputMenu)),
		fixedSection(d, t.addFixed),
		presetsSection(d, t.addPreset),
		outputSection(d),
	)
}

func (t *formTab) View(d *Draft) giode.Element {
	t.draft = d
	if d.M == nil {
		return components.EmptyState("code", "The JSON doesn't parse", "Fix it in the JSON tab; the form comes back as soon as it reads.", nil)
	}
	return t.scroll
}
