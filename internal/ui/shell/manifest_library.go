package shell

import (
	"fmt"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// ManifestLibrary is the sidebar's list of manifests with a filter and
// actions to create and rescan.
type ManifestLibrary struct {
	s       *store.Store
	filter  *giode.InputElement
	list    *giode.ScrollElement
	menu    *ManifestMenu
	add     *components.IconAction
	imp     *components.IconAction
	rescan  *components.IconAction
	rename  *components.PromptDialog
	confirm *components.ConfirmDialog
}

// NewManifestLibrary builds the list. onNew opens the new-manifest wizard.
func NewManifestLibrary(s *store.Store, onNew func()) *ManifestLibrary {
	l := &ManifestLibrary{s: s, menu: NewManifestMenu(s),
		rename: components.NewPromptDialog(), confirm: components.NewConfirmDialog()}
	l.filter = giode.Input.Text("Filter models", theme.Field().With(giode.Styles{FontSize: theme.SizeSM, Padding: giode.SymmetricInset(10, 6)}))
	l.add = components.NewIconAction("plus", "New manifest", onNew)
	l.imp = components.NewIconAction("upload", "Import manifest files", s.PickManifests)
	l.rescan = components.NewIconAction("refresh", "Rescan manifest folders", s.ReloadLibrary)
	l.list = giode.Scroll(l.items, giode.Styles{ScrollBar: theme.ScrollBar()})
	l.menu.OnRename = func(e *library.Entry) {
		l.rename.Ask("Rename manifest", e.Name(), "Rename", func(name string) {
			p, err := library.Rename(e.Doc, name)
			if err != nil {
				s.Error(err)
				return
			}
			if s.Active == e.Doc.Path {
				s.Select(p)
			}
			s.ReloadLibrary()
		})
	}
	l.menu.OnDelete = func(e *library.Entry) {
		l.confirm.Ask("Move to trash?", fmt.Sprintf("“%s” will be moved to the .trash folder next to it. Model files aren't touched.", e.Name()),
			"Move to trash", func() {
				if err := library.Trash(e.Doc.Path); err != nil {
					s.Error(err)
					return
				}
				s.ReloadLibrary()
			})
	}
	return l
}

func (l *ManifestLibrary) items() giode.Element {
	q := strings.ToLower(strings.TrimSpace(l.filter.Text()))
	var rows []giode.Element
	for _, e := range l.s.Entries {
		if q != "" && !strings.Contains(strings.ToLower(e.Name()+" "+e.Arch()), q) {
			continue
		}
		rows = append(rows, ManifestItem(l.s, e, l.menu))
	}
	if len(rows) == 0 {
		msg := "No manifests yet. Create one with +, import one with ↑, or add a folder in Settings."
		if q != "" {
			msg = "Nothing matches."
		}
		if l.s.Scanning() {
			msg = "Scanning…"
		}
		rows = append(rows, giode.Box(giode.Styles{Padding: giode.SymmetricInset(10, 8)}, giode.Text(msg, theme.Caption())))
	}
	return giode.Stack(giode.Styles{Gap: 2, Width: -1, Padding: giode.Inset{Right: 6}}, rows...)
}

// View lays the library out.
func (l *ManifestLibrary) View() giode.Element {
	return giode.Stack(giode.Styles{Width: -1, Height: -1, FlexGrow: 1, Gap: theme.Gap2},
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Padding: giode.Inset{Left: 10}},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(fmt.Sprintf("Models · %d", len(l.s.Entries)), theme.Overline())),
			l.rescan.View(false), l.imp.View(false), l.add.View(false)),
		l.filter,
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, l.list),
		l.menu.View(), l.rename.View(), l.confirm.View(),
	)
}
