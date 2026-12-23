package jobs

import (
	"context"
	"errors"
	"slices"
	"testing"

	"crucible/internal/settings"
	"crucible/internal/worker"
)

func TestStepQueue(t *testing.T) {
	for _, op := range []string{"reverse", "remove", "cancel", "clear", "failed", "empty output"} {
		t.Run(op, func(t *testing.T) {
			var posted []func()
			r := NewRunner(worker.NewClient("", nil, func(f func()) { posted = append(posted, f) }), settings.Defaults(), nil, t.TempDir())
			other := &Job{ID: "other", Group: "other", Status: Running}
			r.Current = other
			group := []*Job{{ID: "a", Group: "workflow"}, {ID: "b", Group: "workflow"}}
			var files []string
			var err error
			r.EnqueueStep(group, func(paths []string, e error) { files, err = paths, e })
			switch op {
			case "reverse":
				r.Move("b", -1)
				for _, j := range r.Queue {
					j.Status = Done
					j.Outputs = []Output{{Path: j.ID + "1"}, {Path: j.ID + "2"}}
					r.addRecent(j)
				}
			case "remove":
				r.Remove("b")
			case "clear":
				r.ClearQueue()
			case "cancel":
				r.CancelStep("workflow")
			case "failed", "empty output":
				r.Queue = r.Queue[1:]
				if op == "failed" {
					r.finish(group[0], Failed, "test error")
				} else {
					r.finish(group[0], Done, "")
				}
				if len(r.Queue) > 0 {
					t.Fatal("pending generation after error")
				}
			}
			if len(posted) != 1 || r.Current != other || other.Cancelling {
				t.Fatalf("step affected unrelated work or posted %d times", len(posted))
			}
			posted[0]()
			switch op {
			case "reverse":
				if err != nil || !slices.Equal(files, []string{"a1", "a2", "b1", "b2"}) {
					t.Fatalf("out of order: %v %v", files, err)
				}
			case "failed", "empty output":
				if err == nil || errors.Is(err, context.Canceled) {
					t.Fatalf("lost failure: %v", err)
				}
			default:
				if !errors.Is(err, context.Canceled) || len(files) > 0 {
					t.Fatalf("not canceled: %v %v", files, err)
				}
			}
		})
	}
}
