package queue

import (
	"slices"
	"testing"

	"crucible/internal/jobs"
	"crucible/internal/ui/store"
)

func TestDropWhileQueueAdvances(t *testing.T) {
	a, b := &jobs.Job{ID: "a"}, &jobs.Job{ID: "b", Paused: true}
	c, d := &jobs.Job{ID: "c"}, &jobs.Job{ID: "d"}
	changes := 0
	runner := &jobs.Runner{Queue: []*jobs.Job{a, b, c, d}, OnChange: func() { changes++ }}
	row := &queueRow{s: &store.Store{Runner: runner}, id: b.ID}

	// A starts after pickup, shifting the source and insertion slots.
	runner.Current, runner.Queue = a, runner.Queue[1:]
	row.move(3)
	if !slices.Equal(runner.Queue, []*jobs.Job{c, d, b}) || !b.Paused || runner.Current != a {
		t.Fatal("dragging a paused job must only change the pending order")
	}
	row.move(0)
	if !slices.Equal(runner.Queue, []*jobs.Job{b, c, d}) || changes != 2 {
		t.Fatal("queue order was not restored and broadcast")
	}
	row.move(1)
	runner.Queue = runner.Queue[1:]
	row.move(2)
	if !slices.Equal(runner.Queue, []*jobs.Job{c, d}) || changes != 2 {
		t.Fatal("a canceled or unchanged drop must leave the queue alone")
	}
}
