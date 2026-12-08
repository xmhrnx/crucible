package store

import "github.com/xmhrnx/giode/v2"

// RevealLabel is "Reveal in Finder" or "Show in Explorer" and so on.
func RevealLabel() string {
	switch {
	case giode.IsPlatform(giode.PlatformMacOS):
		return "Reveal in Finder"
	case giode.IsPlatform(giode.PlatformWindows):
		return "Show in Explorer"
	}
	return "Open containing folder"
}
