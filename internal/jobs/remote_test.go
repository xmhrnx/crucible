package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"crucible/internal/manifest"
	"crucible/internal/settings"
	"crucible/internal/worker"
)

type waitingRemote struct{}

func (waitingRemote) Generate(ctx context.Context, _ RemoteRequest, report func(RemoteProgress)) (RemoteResult, error) {
	report(RemoteProgress{Activity: "Processing", Step: 1, Total: 2})
	<-ctx.Done()
	return RemoteResult{}, ctx.Err()
}

func TestRemoteAfterLocalFailureAndCancel(t *testing.T) {
	posted := make(chan func(), 4)
	r := NewRunner(worker.NewClient("", nil, func(fn func()) { posted <- fn }), &settings.Settings{}, nil, t.TempDir())
	r.Command = func(backend string) (string, []string, []string, error) {
		if backend != "sdcpp" {
			t.Fatalf("unexpected local engine %s", backend)
		}
		return "", nil, nil, errors.New("no local engine")
	}
	local := &Job{ID: "local", Group: "g1", Manifest: &manifest.Manifest{Backend: "sdcpp"}}
	remote := &Job{ID: "remote", Group: "g2", Remote: waitingRemote{}, Manifest: &manifest.Manifest{Backend: "remote"}}
	r.Enqueue(local, remote)
	if local.Status != Failed || r.Current != remote {
		t.Fatal("a missing local engine prevented remote generation")
	}
	drain := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("missing job update")
		}
	}
	drain()
	if remote.Step != 1 || remote.Total != 2 || remote.Activity != "Processing" {
		t.Fatal("missing remote progress")
	}
	r.Cancel()
	drain()
	if remote.Status != Canceled || remote.Remote != nil || r.Current != nil || r.Working() {
		t.Fatal("remote job stayed active after cancel")
	}
}
