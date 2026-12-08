package shell

import (
	"github.com/xmhrnx/giode/v2"
	"golang.org/x/sys/windows"
)

// Windows draws minimize, maximize and close at the bar's end; the title
// starts at the left, as in Windows 11's own apps.
const (
	titleBarVariant   = giode.TitleBarWindows
	titleBarPlacement = giode.TitleBarTitleStart
)

// contentUnderTitleBar reports whether Giode runs the view under the
// title bar: Windows 11 22H2 (build 22621) and later, the same check
// Giode makes. Older versions keep the system's title bar.
func contentUnderTitleBar() bool {
	_, _, build := windows.RtlGetNtVersionNumbers()
	return build&0xFFFF >= 22621
}
