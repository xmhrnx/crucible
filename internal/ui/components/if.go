package components

import "github.com/xmhrnx/giode"

// If returns el when cond holds, else Hidden.
func If(cond bool, el func() giode.Element) giode.Element {
	if !cond {
		return Hidden()
	}
	return el()
}
