package download

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// Manager runs the download list. Its methods and fields are used on one
// goroutine (the UI's); work happens in the background and comes back
// through post.
type Manager struct {
	// Parallel is how many files download at once.
	Parallel int
	// Connections is how many ranged connections fetch one file.
	Connections int
	// Token gives the bearer token for a host ("" for none).
	Token func(host string) string
	// OnChange runs after any change, OnFinish when a task ends.
	OnChange func()
	OnFinish func(*Task)

	Tasks []*Task

	post   func(func())
	client *http.Client
}

// NewManager makes a manager that hands results to the UI with post.
func NewManager(post func(func())) *Manager {
	return &Manager{Parallel: 2, Connections: 4, post: post,
		client: &http.Client{Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 16,
			ResponseHeaderTimeout: 60 * time.Second, TLSHandshakeTimeout: 30 * time.Second,
		}}}
}

// Add queues files. A file already in the list (by destination) isn't
// added twice, and one already on disk is done at once.
func (m *Manager) Add(items ...Item) {
	for _, it := range items {
		if t := m.Find(it.Dest); t != nil {
			if t.State == Failed || t.State == Canceled {
				m.Retry(t)
			}
			continue
		}
		t := &Task{Item: it, Total: it.Size}
		if fi, err := os.Stat(it.Dest); err == nil && (it.Size == 0 || fi.Size() == it.Size) {
			t.State, t.Done, t.Total, t.Finished = Done, fi.Size(), fi.Size(), time.Now()
		}
		m.Tasks = append(m.Tasks, t)
	}
	m.schedule()
	m.changed()
}

// Find is the task saving to dest.
func (m *Manager) Find(dest string) *Task {
	for _, t := range m.Tasks {
		if t.Dest == dest {
			return t
		}
	}
	return nil
}

// Pause stops a task, keeping what it has; Resume continues it.
func (m *Manager) Pause(t *Task) {
	switch t.State {
	case Queued:
		t.State = Paused
	case Running:
		t.pausing = true
		t.cancel()
	}
	m.changed()
}

// Resume queues a paused, failed or canceled task again.
func (m *Manager) Resume(t *Task) { m.Retry(t) }

// Retry queues a task that isn't running.
func (m *Manager) Retry(t *Task) {
	if t.State == Paused || t.State == Failed || t.State == Canceled {
		t.State, t.Err, t.Speed, t.samples = Queued, nil, 0, nil
		m.schedule()
		m.changed()
	}
}

// Cancel stops a task and deletes its partial file.
func (m *Manager) Cancel(t *Task) {
	switch t.State {
	case Running, Verifying:
		t.cancel()
		t.State = Canceled
	case Queued, Paused, Failed:
		t.State = Canceled
		removePart(t.Dest)
	}
	m.schedule()
	m.changed()
}

// ClearFinished drops done and canceled tasks from the list.
func (m *Manager) ClearFinished() {
	kept := m.Tasks[:0]
	for _, t := range m.Tasks {
		if t.State != Done && t.State != Canceled {
			kept = append(kept, t)
		}
	}
	m.Tasks = kept
	m.changed()
}

// Running counts tasks that are queued or running.
func (m *Manager) Running() int {
	n := 0
	for _, t := range m.Tasks {
		if t.Active() {
			n++
		}
	}
	return n
}

func (m *Manager) changed() {
	if m.OnChange != nil {
		m.OnChange()
	}
}

func (m *Manager) schedule() {
	busy := 0
	for _, t := range m.Tasks {
		if t.State == Running || t.State == Verifying {
			busy++
		}
	}
	for _, t := range m.Tasks {
		if busy >= max(m.Parallel, 1) {
			return
		}
		if t.State == Queued && !t.live {
			m.start(t)
			busy++
		}
	}
}

func (m *Manager) start(t *Task) {
	ctx, cancel := context.WithCancel(context.Background())
	t.State, t.cancel, t.pausing, t.Started, t.Err = Running, cancel, false, time.Now(), nil
	t.live = true
	var done, total atomic.Int64
	var verifying atomic.Bool
	total.Store(t.Total)
	f := &fetcher{client: m.client, auth: m.Token, connections: m.Connections, item: t.Item,
		done: &done, total: &total, verifying: &verifying}
	finished := make(chan error, 1)
	go func() { finished <- f.run(ctx) }()
	go func() {
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case err := <-finished:
				m.post(func() { m.end(t, done.Load(), err) })
				return
			case now := <-tick.C:
				d, tot, v := done.Load(), total.Load(), verifying.Load()
				m.post(func() {
					if t.State != Running && t.State != Verifying {
						return
					}
					t.Done, t.Total = d, tot
					if v {
						t.State = Verifying
					}
					t.addSample(now, d)
					m.changed()
				})
			}
		}
	}()
}

func (m *Manager) end(t *Task, done int64, err error) {
	t.cancel()
	t.live = false
	t.Done, t.Speed, t.Finished = done, 0, time.Now()
	switch {
	case t.State == Canceled:
		removePart(t.Dest)
	case t.State == Queued: // canceled, then retried before this run ended
		removePart(t.Dest)
		t.Done, t.Finished = 0, time.Time{}
	case t.pausing:
		t.State = Paused
	case err == nil:
		t.State, t.Done = Done, t.Total
	case errors.Is(err, context.Canceled):
		t.State = Paused
	default:
		t.State, t.Err = Failed, err
	}
	if m.OnFinish != nil && (t.State == Done || t.State == Failed) {
		m.OnFinish(t)
	}
	m.schedule()
	m.changed()
}

func removePart(dest string) {
	os.Remove(dest + ".part")
	os.Remove(dest + ".part.json")
}
