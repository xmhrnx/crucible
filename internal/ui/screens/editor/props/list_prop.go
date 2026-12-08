package props

import (
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
)

// List edits a list of strings as comma-separated text.
func List(key, label, placeholder string, issues manifest.Issues, get func() []string, set func([]string)) giode.Element {
	return Text(key, label, placeholder, issues, func() string { return strings.Join(get(), ", ") }, func(s string) {
		var out []string
		for part := range strings.SplitSeq(s, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
		set(out)
	})
}

// Chips toggles which of a fixed set of values are present.
func Chips(key string, values []string, get func() []string, set func([]string)) giode.Element {
	cur := map[string]bool{}
	for _, v := range get() {
		cur[v] = true
	}
	chips := make([]giode.Element, 0, len(values))
	for _, v := range values {
		on := cur[v]
		chips = append(chips, giode.Keyed("prop-chip", key+"/"+v, func() *chip { return newChip(v) }).View(on, func() {
			var out []string
			for _, x := range values {
				if (x == v) != cur[x] {
					out = append(out, x)
				}
			}
			set(out)
		}))
	}
	return giode.Row(giode.Styles{Gap: 6}, chips...)
}
