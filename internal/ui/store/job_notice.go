package store

import (
	"fmt"
	"time"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
)

// JobFinished tells the user how a run ended: a failure with its reason,
// or how long it took; a batch is reported once, when its last job ends.
func (s *Store) JobFinished(j *jobs.Job) {
	name := j.Manifest.Name
	if j.Warmup {
		switch j.Status {
		case jobs.Failed:
			s.Toast(giode.ToastError, "Loading %s failed: %s", name, j.Err)
		case jobs.Done:
			s.Toast(giode.ToastSuccess, "%s is loaded and ready · %s", name, FormatDuration(j.Finished.Sub(j.Started)))
		}
		return
	}
	switch j.Status {
	case jobs.Failed:
		s.Toast(giode.ToastError, "%s failed: %s", name, j.Err)
	case jobs.Done:
		if j.GroupSize <= 1 {
			s.Toast(giode.ToastSuccess, "%s · done in %s", name, FormatDuration(j.Finished.Sub(j.Started)))
			return
		}
		if s.batchQueued(j.Group) {
			return
		}
		start, done, failed := s.batchStats(j.Group)
		msg := fmt.Sprintf("%s · batch of %d done in %s", name, done, FormatDuration(j.Finished.Sub(start)))
		if failed > 0 {
			msg += fmt.Sprintf(" · %d failed", failed)
		}
		s.Toast(giode.ToastSuccess, "%s", msg)
	}
}

func (s *Store) batchQueued(group string) bool {
	for _, q := range s.Runner.Queue {
		if q.Group == group {
			return true
		}
	}
	return false
}

// batchStats sums up the finished jobs of a batch.
func (s *Store) batchStats(group string) (start time.Time, done, failed int) {
	for _, r := range s.Runner.Recent {
		if r.Group != group {
			continue
		}
		if !r.Started.IsZero() && (start.IsZero() || r.Started.Before(start)) {
			start = r.Started
		}
		switch r.Status {
		case jobs.Done:
			done++
		case jobs.Failed:
			failed++
		}
	}
	return start, done, failed
}

// FormatDuration is a short duration: 4.2s, 3m 07s.
func FormatDuration(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
}

// FormatBytes is a short size: 812 MB, 12.4 GB.
func FormatBytes(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.0f kB", float64(n)/1e3)
}
