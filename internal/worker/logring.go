package worker

import "sync"

// LogLine is one log line of the worker or the app.
type LogLine struct {
	Level string
	Msg   string
}

// LogRing keeps the last N log lines for the logs pane and crash reports.
type LogRing struct {
	mu      sync.Mutex
	lines   []LogLine
	max     int
	version uint64
	// OnAdd, when set, sees each line as it arrives, on the reader's
	// goroutine.
	OnAdd func(LogLine)
}

// NewLogRing keeps at most limit lines.
func NewLogRing(limit int) *LogRing { return &LogRing{max: limit} }

// Add appends a line, dropping the oldest past the limit.
func (r *LogRing) Add(l LogLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, l)
	if len(r.lines) > r.max {
		// Reslicing doesn't copy; append moves the lines to a new array
		// once the old one is full, which drops the dead ones.
		r.lines = r.lines[len(r.lines)-r.max:]
	}
	r.version++
	if r.OnAdd != nil {
		r.mu.Unlock()
		r.OnAdd(l)
		r.mu.Lock()
	}
}

// Version changes whenever lines are added or cleared, so a view can
// skip work while nothing changed.
func (r *LogRing) Version() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version
}

// Lines returns a copy of the kept lines, oldest first.
func (r *LogRing) Lines() []LogLine {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]LogLine{}, r.lines...)
}

// Tail returns the last n lines.
func (r *LogRing) Tail(n int) []LogLine {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.lines
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return append([]LogLine{}, l...)
}

// Clear empties the ring.
func (r *LogRing) Clear() {
	r.mu.Lock()
	r.lines = nil
	r.version++
	r.mu.Unlock()
}
