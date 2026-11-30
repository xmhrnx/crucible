package worker

import "sync"

// LogLine is one line of worker output.
type LogLine struct {
	Level string
	Msg   string
}

// LogRing keeps the last N log lines for the logs pane and crash reports.
type LogRing struct {
	mu    sync.Mutex
	lines []LogLine
	max   int
}

// NewLogRing keeps at most max lines.
func NewLogRing(max int) *LogRing { return &LogRing{max: max} }

// Add appends a line, dropping the oldest past the limit.
func (r *LogRing) Add(l LogLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, l)
	if len(r.lines) > r.max {
		r.lines = append([]LogLine{}, r.lines[len(r.lines)-r.max:]...)
	}
}

// Lines returns a copy of the kept lines, oldest first.
func (r *LogRing) Lines() []LogLine {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]LogLine{}, r.lines...)
}

// Tail returns the last n lines.
func (r *LogRing) Tail(n int) []LogLine {
	l := r.Lines()
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return l
}

// Clear empties the ring.
func (r *LogRing) Clear() {
	r.mu.Lock()
	r.lines = nil
	r.mu.Unlock()
}
