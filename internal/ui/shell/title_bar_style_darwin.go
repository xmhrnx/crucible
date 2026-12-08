package shell

import "github.com/xmhrnx/giode/v2"

// macOS draws the traffic lights at the bar's start; the title is
// centered, as in Finder and Safari.
const (
	titleBarVariant   = giode.TitleBarMac
	titleBarPlacement = giode.TitleBarTitleCenter
)

// contentUnderTitleBar: macOS always runs the view under a transparent
// title bar.
func contentUnderTitleBar() bool { return true }
