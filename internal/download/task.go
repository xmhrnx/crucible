// Package download fetches model files: several ranged connections per
// file, resumable across restarts, retried with backoff, checked against
// their SHA-256, with a disk-space check before starting. Hugging Face's
// checksum header is used when the manifest gives none.
package download

import (
	"context"
	"time"
)

// Item is one file to fetch.
type Item struct {
	URL    string
	Dest   string
	SHA256 string // "" checks against the server's, when it has one
	Size   int64  // expected size, 0 when unknown
	Label  string // what it is, for the list
}

// State is where a task is.
type State int

// Task states.
const (
	Queued State = iota
	Running
	Verifying
	Paused
	Done
	Failed
	Canceled
)

func (s State) String() string {
	return [...]string{"Queued", "Downloading", "Verifying", "Paused", "Done", "Failed", "Canceled"}[s]
}

// Task is a file in the download list. Its fields are read and written on
// the manager's goroutine (the UI's).
type Task struct {
	Item
	State       State
	Done, Total int64
	// Speed is the recent rate in bytes per second.
	Speed    float64
	Err      error
	Started  time.Time
	Finished time.Time

	cancel  context.CancelFunc
	pausing bool
	// live is set until the background run has ended, which is after a
	// cancel; a retry waits for it.
	live    bool
	samples []sample
}

type sample struct {
	at   time.Time
	done int64
}

// ETA is the time left at the recent rate, 0 when unknown.
func (t *Task) ETA() time.Duration {
	if t.Speed <= 0 || t.Total <= 0 {
		return 0
	}
	return time.Duration(float64(t.Total-t.Done) / t.Speed * float64(time.Second))
}

// Active reports a task that is queued, running or verifying.
func (t *Task) Active() bool { return t.State == Queued || t.State == Running || t.State == Verifying }

func (t *Task) addSample(now time.Time, done int64) {
	t.samples = append(t.samples, sample{now, done})
	for len(t.samples) > 2 && now.Sub(t.samples[0].at) > 5*time.Second {
		t.samples = t.samples[1:]
	}
	if first := t.samples[0]; now.Sub(first.at) > 500*time.Millisecond {
		t.Speed = float64(done-first.done) / now.Sub(first.at).Seconds()
	}
}
