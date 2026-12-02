package shell

import (
	"crucible/internal/appinfo"
	"crucible/internal/ui/store"
)

// TitleBar shows what is open in the window's native frame: on macOS a
// title row the view lays out under the transparent title bar, beside the
// native window buttons (title_bar_darwin.go); elsewhere the native
// title itself (title_bar_other.go). The sidebar carries the brand.
type TitleBar struct {
	s *store.Store
	platformBar
}

// NewTitleBar creates the bar.
func NewTitleBar(s *store.Store) *TitleBar {
	return &TitleBar{s: s, platformBar: newPlatformBar(s)}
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

// title is the current screen and, on Create and the editor, its model.
func (t *TitleBar) title() string {
	title := screenTitles[t.s.Screen]
	path := t.s.Active
	if t.s.Screen == store.ScreenEditor {
		path = t.s.Editing
	}
	if e := t.s.Entry(path); e != nil && (t.s.Screen == store.ScreenRun || t.s.Screen == store.ScreenEditor) {
		title += " · " + e.Name()
	}
	return title
}

// windowTitle is the title the system shows (window switcher, taskbar).
func (t *TitleBar) windowTitle() string { return t.title() + " — " + appinfo.Name }
