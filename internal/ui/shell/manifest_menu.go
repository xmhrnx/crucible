package shell

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/ui/store"
)

// ManifestMenu is the context menu of a manifest in the library.
type ManifestMenu struct {
	s      *store.Store
	menu   *giode.MenuElement
	target *library.Entry
	// OnRename asks the shell to show the rename dialog.
	OnRename func(e *library.Entry)
	// OnDelete asks the shell to confirm a delete.
	OnDelete func(e *library.Entry)
}

// NewManifestMenu builds the menu once.
func NewManifestMenu(s *store.Store) *ManifestMenu {
	m := &ManifestMenu{s: s}
	m.menu = giode.Menu().
		Item("Run", func() { m.s.Select(m.target.Doc.Path); m.s.Go(store.ScreenRun) }).
		Item("Edit", func() { m.s.Select(m.target.Doc.Path); m.s.Editing = m.target.Doc.Path; m.s.Go(store.ScreenEditor) }).
		Separator().
		Item("Duplicate", func() {
			p, err := library.Duplicate(m.target.Doc)
			if err != nil {
				m.s.Error(err)
				return
			}
			m.s.RefreshEntry(p)
			m.s.Toast(giode.ToastSuccess, "Duplicated")
		}).
		Item("Rename…", func() {
			if m.OnRename != nil {
				m.OnRename(m.target)
			}
		}).
		Item(store.RevealLabel(), func() { m.s.Error(store.Reveal(m.target.Doc.Path)) }).
		Separator().
		Item("Move to trash", func() {
			if m.OnDelete != nil {
				m.OnDelete(m.target)
			}
		})
	return m
}

// Open shows the menu for an entry at the click.
func (m *ManifestMenu) Open(e *library.Entry, ev giode.ClickEvent) {
	m.target = e
	m.menu.OpenAtClick(ev)
}

// View lays the (out-of-flow) menu out.
func (m *ManifestMenu) View() giode.Element { return m.menu }
