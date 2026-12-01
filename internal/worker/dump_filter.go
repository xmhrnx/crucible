package worker

import (
	"fmt"
	"regexp"
	"strings"
)

// dumpFilter shortens Go's crash dumps in the worker's stderr. After a
// crash Go prints every goroutine (the GC workers, the reader...) and the
// CPU registers: thousands of lines that bury the cause and slow the log
// view. It keeps the first goroutine, the one that crashed, and replaces
// the rest with a count.
type dumpFilter struct {
	goroutines int
	skipping   bool
	skipped    int
}

var (
	crashStartRe = regexp.MustCompile(`^(SIG[A-Z]+: |panic: |fatal error: )`)
	goroutineRe  = regexp.MustCompile(`^goroutine \d+ `)
	registerRe   = regexp.MustCompile(`^(r\d+|lr|sp|pc|fault)\s+0x[0-9a-f]+$`)
	frameRe      = regexp.MustCompile(`^[\w./*()\[\]{}-]+\(.*\)$`)
)

// feed takes one stderr line and returns the lines to log.
func (f *dumpFilter) feed(line string) []string {
	switch {
	case registerRe.MatchString(line):
		return nil
	case crashStartRe.MatchString(line):
		out := f.flush()
		f.goroutines = 0
		return append(out, line)
	case goroutineRe.MatchString(line):
		f.goroutines++
		if f.goroutines > 1 {
			f.skipping = true
			f.skipped++
			return nil
		}
		return []string{line}
	case f.skipping && traceLine(line):
		return nil
	}
	return append(f.flush(), line)
}

// flush ends a skipped stretch with a note of what was left out.
func (f *dumpFilter) flush() []string {
	if !f.skipping {
		return nil
	}
	n := f.skipped
	f.skipping, f.skipped = false, 0
	return []string{fmt.Sprintf("… %d more goroutine%s omitted", n, plural(n))}
}

func traceLine(l string) bool {
	return l == "" || strings.HasPrefix(l, "\t") || strings.HasPrefix(l, "created by ") ||
		strings.HasPrefix(l, "...") || frameRe.MatchString(l)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
