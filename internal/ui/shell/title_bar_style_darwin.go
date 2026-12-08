package shell

import "github.com/xmhrnx/giode/v2"

// CustomFrame: macOS keeps its frame; the view runs under a transparent
// title bar (NativeFrame.ContentUnderTitleBar) with the traffic lights.
const CustomFrame = false

// The bar leaves room for the traffic lights at its start; the title is
// centered, as in Finder and Safari.
const (
	titleBarVariant   = giode.TitleBarMac
	titleBarPlacement = giode.TitleBarTitleCenter
	nativeButtons     = true
)
