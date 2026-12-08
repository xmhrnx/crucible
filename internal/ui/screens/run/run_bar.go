package run

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// runBar is the bottom of the form: progress, the Run, Queue and Cancel
// buttons and a hint when something is missing.
type runBar struct {
	s      *store.Store
	run    *giode.ButtonElement
	queue  *giode.ButtonElement
	cancel *giode.ButtonElement
	engine *engineControls
}

func newRunBar(s *store.Store) *runBar {
	b := &runBar{s: s, engine: newEngineControls(s)}
	go1 := func(now bool) func() {
		return func() {
			f := s.ActiveForm()
			if f == nil {
				return
			}
			if err := submit(s, f, now); err != nil {
				s.Error(err)
			}
		}
	}
	b.run = giode.Button("Generate", theme.PrimaryButton().With(giode.Styles{
		BackgroundGradient: giode.Linear(90, "theme.primary", "theme.accent"), Padding: giode.SymmetricInset(18, 10), FontSize: theme.SizeMD, Width: -1,
	})).Icon(theme.Icon("flame", 16, theme.OnPrimary)).OnClick(go1(true))
	b.queue = components.NewButton(components.ButtonSecondary, "Queue", "plus", go1(false))
	b.cancel = components.NewButton(components.ButtonOutline, "Cancel", "stop", s.Runner.Cancel)
	return b
}

func (b *runBar) View(f *store.Form) giode.Element {
	r := b.s.Runner
	hint := missing(b.s, f)
	b.run.Disabled(hint != "")
	b.queue.Disabled(hint != "")
	label := "Generate"
	if f.Manifest.Tasks[0] == "edit" {
		label = "Apply edit"
	}
	if r.Busy() {
		label = "Run next"
	}
	b.run.Label(label)
	buttons := []giode.Element{giode.Box(giode.Styles{FlexGrow: 1}, b.run), b.queue}
	if r.Busy() || r.Starting() {
		if r.Busy() && r.Current.Cancelling {
			b.cancel.Label("Cancelling…").Disabled(true)
		} else {
			b.cancel.Label("Cancel").Disabled(false)
		}
		buttons = append(buttons, b.cancel)
	}
	status := progressCard(r)
	switch {
	case r.Starting():
		status = startingCard(r)
	case !r.Busy():
		status = failureNote(r, f.Path)
	}
	kids := []giode.Element{status, b.engine.View(f),
		giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap}, buttons...)}
	switch {
	case hint != "":
		kids = append(kids, giode.Text(hint, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted}))
	case r.Busy() && !r.CanCancel:
		kids = append(kids, giode.Text("This backend can't stop mid-run: cancel restarts the worker and unloads the model.",
			giode.Styles{FontSize: theme.SizeXS, Color: theme.Warning}))
	default:
		kids = append(kids, giode.Row(giode.Styles{Gap: 6, Align: giode.AlignCenter},
			components.Kbd("Mod+Enter"), giode.Text("generate", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}),
			components.Kbd("Mod+Shift+Enter"), giode.Text("queue", giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 10, Padding: giode.UniformInset(16), Background: theme.Surface,
		BorderColor: theme.Border}, kids...)
}

// Submit runs (now) or queues the active form; used by shortcuts.
func (b *runBar) Submit(now bool) {
	if now {
		b.run.Click()
	} else {
		b.queue.Click()
	}
}
