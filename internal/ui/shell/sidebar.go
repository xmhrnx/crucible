package shell

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Sidebar is the left column: brand, navigation and the manifest library.
type Sidebar struct {
	s       *store.Store
	library *ManifestLibrary
}

// NewSidebar builds the sidebar; onNew opens the new-manifest wizard.
func NewSidebar(s *store.Store, onNew func()) *Sidebar {
	return &Sidebar{s: s, library: NewManifestLibrary(s, onNew)}
}

// View lays the sidebar out.
func (b *Sidebar) View() giode.Element {
	r := b.s.Runner
	queued := len(r.Queue)
	if r.Current != nil {
		queued++
	}
	return giode.Stack(giode.Styles{Width: theme.SidebarWidth, Height: -1, Background: theme.Sidebar,
		Padding: giode.Inset{Right: 10, Bottom: 10, Left: 10}},
		Brand(),
		giode.Stack(giode.Styles{Gap: 2, Width: -1},
			NavItem(b.s, store.ScreenRun, "flame", "Create", 0),
			NavItem(b.s, store.ScreenQueue, "list", "Queue", queued),
			NavItem(b.s, store.ScreenHistory, "images", "History", 0),
			NavItem(b.s, store.ScreenDownloads, "download", "Downloads", b.s.Downloads.Running()),
			NavItem(b.s, store.ScreenEditor, "code", "Manifest editor", 0),
		),
		giode.Box(giode.Styles{Height: 1, Width: -1, Background: theme.Border, Margin: giode.SymmetricInset(4, 14)}),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, b.library.View()),
		giode.Box(giode.Styles{Height: 1, Width: -1, Background: theme.Border, Margin: giode.SymmetricInset(4, 10)}),
		giode.Stack(giode.Styles{Gap: 2, Width: -1},
			NavItem(b.s, store.ScreenLogs, "terminal", "Logs", 0),
			NavItem(b.s, store.ScreenSettings, "settings", "Settings", 0),
		),
	)
}
