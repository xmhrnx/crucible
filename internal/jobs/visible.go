package jobs

import (
	"fmt"

	"crucible/internal/manifest"
)

// Visible reports whether an input's visible_if conditions hold for the
// current values.
func Visible(in manifest.Input, v Values) bool {
	for id, want := range in.VisibleIf {
		got := fmt.Sprint(plain(v[id]))
		switch w := want.(type) {
		case []any:
			ok := false
			for _, x := range w {
				if fmt.Sprint(x) == got {
					ok = true
				}
			}
			if !ok {
				return false
			}
		default:
			if fmt.Sprint(w) != got {
				return false
			}
		}
	}
	return true
}

func plain(v any) any {
	switch t := v.(type) {
	case SeedValue:
		return t.Seed
	case int:
		return float64(t)
	}
	return v
}
