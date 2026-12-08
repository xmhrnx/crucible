//go:build !darwin && !windows

package shell

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/store"
)

// CustomFrame: Linux keeps the system's frame.
const CustomFrame = false

// platformBar keeps the native title bar's text current; the frame itself
// takes the app's colors from Config.NativeFrame.
type platformBar struct {
	last string
}

func newPlatformBar(*store.Store) platformBar { return platformBar{} }

// View sets the native title when it changes; nothing is drawn.
func (t *TitleBar) View() giode.Element {
	if w := t.windowTitle(); w != t.last {
		t.last = w
		t.s.App.SetTitle(w)
	}
	return giode.Box(giode.Styles{})
}
