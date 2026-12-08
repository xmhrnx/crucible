package components

import "github.com/xmhrnx/giode/v2"

// Spacer takes the remaining space along its parent's main axis.
func Spacer() giode.Element { return giode.Box(giode.Styles{FlexGrow: 1}) }
