//go:build darwin || windows

package shell

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/components/titlebar"

	"crucible/internal/appinfo"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// platformBar is the title row the app draws: on Windows the whole frame's
// title bar, buttons included; on macOS the row under the transparent
// title bar, beside the traffic lights. It holds the title and the drag
// area.
type platformBar struct {
	bar  *titlebar.TitleBar
	last string
}

func newPlatformBar(s *store.Store) platformBar {
	bar := giode.TitleBar(s.App, appinfo.Name, giode.Styles{Background: theme.Surface, Color: theme.Muted,
		FontSize: theme.SizeSM, BorderWidth: 1, BorderColor: theme.Border}).
		Variant(titleBarVariant).
		TitlePlacement(titleBarPlacement).
		TitleMaxWidth(560)
	if nativeButtons {
		bar.NativeButtons()
	}
	return platformBar{bar: bar}
}

// View lays the row out with the current screen and model.
func (t *TitleBar) View() giode.Element {
	if w := t.windowTitle(); w != t.last {
		t.last = w
		t.s.App.SetTitle(w) // the taskbar's, Dock's and window switcher's name for the window
	}
	t.bar.Title(t.title())
	return t.bar
}
