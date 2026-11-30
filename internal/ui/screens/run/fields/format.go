package fields

import (
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

func ftoa(v float64, decimals int) string { return strconv.FormatFloat(v, 'f', decimals, 64) }

// decimalsFor picks how many decimals a step needs.
func decimalsFor(step float64) int {
	s := strconv.FormatFloat(step, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return len(s) - i - 1
	}
	return 0
}
