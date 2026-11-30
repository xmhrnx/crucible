package settings

import "strconv"

func itoa(n int) string { return strconv.Itoa(n) }

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
