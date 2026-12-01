package run

import (
	"strconv"
	"time"

	"crucible/internal/ui/store"
)

func itoa(n int) string { return strconv.Itoa(n) }

func dur(d time.Duration) string { return store.FormatDuration(d) }
