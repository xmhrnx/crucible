package shell

import "github.com/xmhrnx/giode/v2"

// CustomFrame: on Windows the app draws its whole frame (Config.Frameless):
// the title bar with its own minimize, maximize and close buttons.
const CustomFrame = true

// The title starts at the left and the bar's buttons sit at its end, as
// in Windows 11's own apps.
const (
	titleBarVariant   = giode.TitleBarWindows
	titleBarPlacement = giode.TitleBarTitleStart
	nativeButtons     = false
)
