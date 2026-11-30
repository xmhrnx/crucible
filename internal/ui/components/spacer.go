package components

import "github.com/xmhrnx/giode"

// Spacer takes the remaining space along its parent's main axis.
func Spacer() giode.Element { return giode.Box(giode.Styles{FlexGrow: 1}) }
