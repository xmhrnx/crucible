package jobs

import (
	"context"
	"errors"
	"time"
)

// EnqueueStep tracks exactly one planned group, independently of the bounded
// Recent list. Report files in planning order even if the queue is reordered.
// Post the continuation after the runner has finished updating its queue.
func (r *Runner) EnqueueStep(group []*Job, done func([]string, error)) {
	remaining := len(group)
	settle := func(j *Job) {
		if remaining == 0 {
			return
		}
		remaining--
		var err error
		switch j.Status {
		case Failed:
			err = errors.New(j.Err)
		case Canceled:
			err = context.Canceled
		case Done:
			if len(j.Outputs) == 0 {
				err = errors.New("the model produced no output")
			}
		}
		if err != nil {
			remaining = 0
			r.Client.Post(func() { done(nil, err) })
			return
		}
		if remaining != 0 {
			return
		}
		var paths []string
		for _, job := range group {
			for _, out := range job.Outputs {
				paths = append(paths, out.Path)
			}
		}
		r.Client.Post(func() { done(paths, nil) })
	}
	for _, j := range group {
		j.settle = settle
	}
	r.Enqueue(group...)
}

// CancelStep never cancels another user's work ahead of this group.
func (r *Runner) CancelStep(group string) {
	if group == "" {
		return
	}
	if j := r.Current; j != nil && j.Group == group {
		r.Cancel()
		return
	}
	for _, j := range r.Queue {
		if j.Group == group {
			r.dropQueued(j)
			r.changed()
			return
		}
	}
}

func (j *Job) settled() {
	if fn := j.settle; fn != nil {
		j.settle = nil
		fn(j)
	}
}

func (j *Job) removed() {
	if j.settle != nil {
		j.Status, j.Finished, j.Remote = Canceled, time.Now(), nil
		j.settled()
	}
}
