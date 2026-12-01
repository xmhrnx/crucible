package run

import (
	"strconv"
	"time"

	"crucible/internal/ui/store"
)

func itoa(n int) string { return strconv.Itoa(n) }

func dur(d time.Duration) string { return store.FormatDuration(d) }

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func secondsDur(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
