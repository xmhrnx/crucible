package wizard

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/library"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Dialog is the New manifest wizard.
type Dialog struct {
	s      *store.Store
	open   bool
	step   int
	arch   string
	files  map[string]string
	dialog *giode.DialogElement
	scroll *giode.ScrollElement
	name   *giode.InputElement
	next   *giode.ButtonElement
	back   *giode.ButtonElement
	scan   *giode.ButtonElement
	cancel *giode.ButtonElement
	note   string
}

// New builds the wizard.
func New(s *store.Store) *Dialog {
	w := &Dialog{s: s, files: map[string]string{}}
	w.name = giode.Input.Text("e.g. Flux dev Q8", theme.Field())
	w.next = components.NewButton(components.ButtonPrimary, "Continue", "", w.advance)
	w.back = components.NewButton(components.ButtonGhost, "Back", "", func() { w.step = 0 })
	w.cancel = components.NewButton(components.ButtonGhost, "Cancel", "", func() { w.open = false })
	w.scan = components.NewButton(components.ButtonSecondary, "Scan folder", "search", w.scanFolder)
	w.scroll = giode.Scroll(w.body, giode.Styles{ScrollBar: theme.ScrollBar()})
	w.dialog = giode.Dialog(&w.open, w.content, giode.Styles{Background: theme.Surface, BorderRadius: theme.RadiusXL,
		BorderColor: theme.Border, BorderWidth: 1, Width: 760, Height: 620})
	return w
}

// Open starts the wizard from the first step.
func (w *Dialog) Open() {
	w.step, w.arch, w.note = 0, "", ""
	w.files = map[string]string{}
	w.name.SetText("")
	w.open = true
}

func (w *Dialog) advance() {
	if w.step == 0 {
		if w.arch == "" {
			return
		}
		w.step = 1
		if w.name.Text() == "" {
			c, _ := engine.Lookup(w.arch)
			w.name.SetText(c.Label)
		}
		return
	}
	path, err := build(w.arch, w.name.Text(), w.s.ManifestDir(), w.files)
	if err != nil {
		w.s.Error(err)
		return
	}
	w.open = false
	w.s.RefreshEntry(path)
	w.s.Select(path)
	w.s.Editing = path
	w.s.Go(store.ScreenEditor)
	w.s.Toast(giode.ToastSuccess, "Manifest created. Check the form inputs, then run it.")
}

// scanFolder guesses each slot's file from a folder of model files.
func (w *Dialog) scanFolder() {
	w.s.PickFolder("Folder with the model's files", func(dir string) {
		go func() {
			guesses, err := library.ScanFolder(dir)
			w.s.App.Post(func() {
				if err != nil {
					w.s.Error(err)
					return
				}
				filled := 0
				c, _ := engine.Lookup(w.arch)
				for _, sl := range slotsFor(c) {
					for _, g := range guesses {
						if g.Role == sl.role && w.files[sl.role] == "" {
							w.files[sl.role] = g.Path
							filled++
							break
						}
					}
				}
				w.note = fmt.Sprintf("Found %d model files and filled %d slots. Check them before creating.", len(guesses), filled)
			})
		}()
	})
}

func (w *Dialog) body() giode.Element {
	if w.step == 0 {
		cards := []giode.Element{}
		for _, c := range engine.Capabilities() {
			key := c.Key
			cards = append(cards, archCard(c, w.arch == key, func() { w.arch = key }))
		}
		return giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr", Gap: theme.Gap3}, cards...)
	}
	c, _ := engine.Lookup(w.arch)
	rows := []giode.Element{components.FieldRow("Name", "", nil, w.name, nil)}
	for _, sl := range slotsFor(c) {
		role := sl.role
		rows = append(rows, fileSlotRow(w.s, role, sl.label, sl.optional, w.files[role], func(p string) { w.files[role] = p }))
	}
	if w.note != "" {
		rows = append(rows, components.Banner(components.BannerInfo, "Folder scanned", w.note))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap3}, rows...)
}

func (w *Dialog) content() giode.Element {
	title, sub := "New manifest", "Which kind of model is it?"
	var footer []giode.Element
	if w.step == 1 {
		c, _ := engine.Lookup(w.arch)
		title, sub = c.Label, "Point at the files. Missing ones can be added later in the editor."
		w.next.Label("Create manifest")
		footer = append(footer, w.back, w.scan)
	} else {
		w.next.Label("Continue")
		w.next.Disabled(w.arch == "")
	}
	if w.step == 1 {
		w.next.Disabled(false)
	}
	footer = append(footer, components.Spacer(), w.cancel, w.next)
	return giode.Stack(giode.Styles{Width: -1, Height: -1, Gap: theme.Gap4},
		giode.Stack(giode.Styles{Gap: 4},
			giode.Text(fmt.Sprintf("Step %d of 2", w.step+1), theme.Overline()),
			giode.Text(title, theme.Title()),
			giode.Text(sub, theme.Caption())),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, w.scroll),
		giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap}, footer...))
}

// View lays the dialog out (it takes no space).
func (w *Dialog) View() giode.Element { return w.dialog }
