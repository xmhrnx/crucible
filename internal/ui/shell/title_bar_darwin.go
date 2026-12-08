//go:build darwin

package shell

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/components/titlebar"

	"crucible/internal/appinfo"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// platformBar is the title row under macOS's transparent title bar: the
// native traffic lights stay, the row holds the title and the drag area.
type platformBar struct {
	bar  *titlebar.TitleBar
	last string
}

func newPlatformBar(s *store.Store) platformBar {
	bar := giode.TitleBar(s.App, appinfo.Name, giode.Styles{Background: theme.Surface, Color: theme.Muted,
		FontSize: theme.SizeSM, BorderWidth: 1, BorderColor: theme.Border}).
		Variant(giode.TitleBarMac).
		NativeButtons().
		TitlePlacement(giode.TitleBarTitleCenter).
		TitleMaxWidth(560)
	return platformBar{bar: bar}
}

// View lays the row out with the current screen and model.
func (t *TitleBar) View() giode.Element {
	t.bar.Title(t.title())
	if w := t.windowTitle(); w != t.last {
		t.last = w
		t.s.App.SetTitle(w) // the Dock's and Mission Control's name for the window
	}
	return t.bar
}
