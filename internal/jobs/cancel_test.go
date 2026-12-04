package jobs

import (
	"testing"
	"time"
)

// Cancelling while the worker starts drops the first queued job and the
// rest of its batch, and leaves other work queued.
func TestCancelDropsBatch(t *testing.T) {
	a1, a2 := &Job{ID: "a1", Group: "a"}, &Job{ID: "a2", Group: "a"}
	b := &Job{ID: "b"}
	r := &Runner{State: WorkerStarting, Queue: []*Job{a1, b, a2}}
	if !r.Starting() {
		t.Fatal("not starting")
	}
	r.Cancel()
	if len(r.Queue) != 1 || r.Queue[0] != b {
		t.Fatalf("queue: %v", r.Queue)
	}
	if a1.Status != Canceled || a2.Status != Canceled || len(r.Recent) != 2 {
		t.Fatalf("a1 %v a2 %v recent %d", a1.Status, a2.Status, len(r.Recent))
	}
}

// The running job's queued batch mates go with it.
func TestDropQueuedRunningBatch(t *testing.T) {
	cur, next, other := &Job{Group: "g"}, &Job{Group: "g"}, &Job{}
	r := &Runner{Current: cur, Queue: []*Job{next, other}}
	r.dropQueued(cur)
	if len(r.Queue) != 1 || r.Queue[0] != other || next.Status != Canceled {
		t.Fatalf("queue %v next %v", r.Queue, next.Status)
	}
}

// A batch's counts go past the 50 finished jobs Recent keeps.
func TestBatchCountsPastRecent(t *testing.T) {
	r := &Runner{}
	start := time.Now().Add(-time.Hour)
	for i := 0; i < 120; i++ {
		st := Done
		if i%10 == 0 {
			st = Failed
		}
		r.addRecent(&Job{Group: "g", GroupIndex: i, GroupSize: 130, Status: st, Started: start.Add(time.Duration(i) * time.Second)})
	}
	b := r.Batch("g")
	if len(r.Recent) != maxRecent || b.Finished() != 120 || b.Done != 108 || b.Failed != 12 || !b.Start.Equal(start) {
		t.Fatalf("recent %d, batch %+v", len(r.Recent), b)
	}
	r.addRecent(&Job{ID: "single", GroupSize: 1, Status: Done})
	if len(r.batches) != 1 {
		t.Errorf("single jobs shouldn't be counted as batches: %v", r.batches)
	}
}
