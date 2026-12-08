package components

import "github.com/xmhrnx/giode/v2"

// Hidden is an element that takes no space and draws nothing.
func Hidden() giode.Element { return giode.Box(giode.Styles{Display: giode.DisplayNone}) }
