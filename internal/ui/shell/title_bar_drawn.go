//go:build darwin || windows

package shell

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/components/titlebar"

	"crucible/internal/appinfo"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// platformBar is the title row where the view runs under the title bar
// (NativeFrame.ContentUnderTitleBar): the system's window buttons stay,
// the row holds the title and the drag area. Where the system keeps its
// own title bar (Windows before 11 22H2), it only keeps that bar's text
// current.
type platformBar struct {
	bar  *titlebar.TitleBar
	last string
}

func newPlatformBar(s *store.Store) platformBar {
	if !contentUnderTitleBar() {
		return platformBar{}
	}
	bar := giode.TitleBar(s.App, appinfo.Name, giode.Styles{Background: theme.Surface, Color: theme.Muted,
		FontSize: theme.SizeSM, BorderWidth: 1, BorderColor: theme.Border}).
		Variant(titleBarVariant).
		NativeButtons().
		TitlePlacement(titleBarPlacement).
		TitleMaxWidth(560)
	return platformBar{bar: bar}
}

// View lays the row out with the current screen and model, or sets the
// native title where the system draws the title bar.
func (t *TitleBar) View() giode.Element {
	if w := t.windowTitle(); w != t.last {
		t.last = w
		t.s.App.SetTitle(w) // the taskbar's, Dock's and window switcher's name for the window
	}
	if t.bar == nil {
		return giode.Box(giode.Styles{})
	}
	t.bar.Title(t.title())
	return t.bar
}
