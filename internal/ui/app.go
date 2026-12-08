// Package ui is the desktop interface. Root composes the shell and the
// screens; Launch creates the window and wires it to the worker.
package ui

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/screens/run"
	"crucible/internal/ui/screens/wizard"
	"crucible/internal/ui/shell"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Screen is a top-level page.
type Screen interface {
	View() giode.Element
}

// Root is the whole window.
type Root struct {
	s       *store.Store
	bar     *shell.TitleBar
	sidebar *shell.Sidebar
	status  *shell.StatusBar
	crash   *shell.CrashBanner
	run     *run.Screen
	screens map[store.Screen]Screen
	wizard  *wizard.Dialog
	report  *shell.ImportReport
	dialogs []giode.Element
}

// View builds the frame every frame.
func (r *Root) View() giode.Element {
	giode.Shortcuts(
		giode.Shortcut("Mod+Enter", func() { r.run.Submit(true) }),
		giode.Shortcut("Mod+Shift+Enter", func() { r.run.Submit(false) }),
		giode.Shortcut("Mod+1", func() { r.s.Go(store.ScreenRun) }),
		giode.Shortcut("Mod+2", func() { r.s.Go(store.ScreenQueue) }),
		giode.Shortcut("Mod+3", func() { r.s.Go(store.ScreenHistory) }),
		giode.Shortcut("Mod+4", func() { r.s.Go(store.ScreenEditor) }),
		giode.Shortcut("Mod+,", func() { r.s.Go(store.ScreenSettings) }),
		giode.Shortcut("Mod+L", func() { r.s.Go(store.ScreenLogs) }),
	)
	var page Screen = r.run
	if sc, ok := r.screens[r.s.Screen]; ok {
		page = sc
	}
	main := giode.Stack(giode.Styles{FlexGrow: 1, Height: -1, Background: theme.Bg},
		r.crash.View(),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, page.View()),
	)
	kids := []giode.Element{
		r.bar.View(),
		giode.Row(giode.Styles{Width: -1, FlexGrow: 1, Wrap: giode.WrapNoWrap},
			r.sidebar.View(),
			giode.Box(giode.Styles{Width: 1, Height: -1, Background: theme.Border}),
			main),
		giode.Box(giode.Styles{Height: 1, Width: -1, Background: theme.Border}),
		r.status.View(),
		r.s.Toasts,
	}
	kids = append(kids, r.dialogs...)
	kids = append(kids, r.report.View())
	// No background of its own: the window's (Config.Background) is the
	// same color and leaves the system's window buttons a clear place on
	// Windows 11, where they're drawn over the view; painting here would
	// hide them.
	return giode.Stack(giode.Styles{Width: -1, Height: -1, Color: theme.Text}, kids...)
}
