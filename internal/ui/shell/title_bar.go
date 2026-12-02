package shell

import (
	"github.com/xmhrnx/giode"
	"github.com/xmhrnx/giode/ui/components/titlebar"

	"crucible/internal/appinfo"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// TitleBar is the window's own title bar (the window is frameless): what
// is open, and the system's window buttons in the app's theme. The
// sidebar carries the brand.
type TitleBar struct {
	s   *store.Store
	bar *titlebar.TitleBar
}

// NewTitleBar creates the bar.
func NewTitleBar(s *store.Store) *TitleBar {
	bar := giode.TitleBar(s.App, appinfo.Name, giode.Styles{Background: theme.Surface, Color: theme.Muted,
		FontSize: theme.SizeSM, BorderWidth: 1, BorderColor: theme.Border}).
		Variant(giode.TitleBarSystemVariant()).
		TitlePlacement(giode.TitleBarTitleCenter).
		TitleMaxWidth(560)
	return &TitleBar{s: s, bar: bar}
}

var screenTitles = map[store.Screen]string{
	store.ScreenRun:       "Create",
	store.ScreenQueue:     "Queue",
	store.ScreenHistory:   "History",
	store.ScreenEditor:    "Manifest editor",
	store.ScreenSettings:  "Settings",
	store.ScreenLogs:      "Logs",
	store.ScreenDownloads: "Downloads",
	store.ScreenPrompts:   "Prompts per image",
}

// View lays the bar out with the current screen and model.
func (t *TitleBar) View() giode.Element {
	title := screenTitles[t.s.Screen]
	path := t.s.Active
	if t.s.Screen == store.ScreenEditor {
		path = t.s.Editing
	}
	if e := t.s.Entry(path); e != nil && (t.s.Screen == store.ScreenRun || t.s.Screen == store.ScreenEditor) {
		title += " · " + e.Name()
	}
	t.bar.Title(title)
	return t.bar
}
