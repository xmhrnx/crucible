package worker

import (
	"context"
	"image"
	"testing"
	"time"

	"crucible/internal/engine"
)

type localEngine struct {
	started  chan struct{}
	unloaded chan struct{}
}

func (b *localEngine) Name() string                                                  { return "sdcpp" }
func (b *localEngine) Version() string                                               { return "test-version" }
func (b *localEngine) Device() string                                                { return "CPU" }
func (b *localEngine) CanCancel() bool                                               { return true }
func (b *localEngine) Memory() engine.Memory                                         { return engine.Memory{} }
func (b *localEngine) Load(context.Context, engine.LoadSpec, engine.Callbacks) error { return nil }
func (b *localEngine) Unload() error                                                 { close(b.unloaded); return nil }
func (b *localEngine) Generate(ctx context.Context, p engine.Params, cb engine.Callbacks) ([]*image.RGBA, engine.Timings, error) {
	if p.Prompt == "cancel" {
		close(b.started)
		<-ctx.Done()
		return nil, engine.Timings{}, engine.ErrCanceled
	}
	return []*image.RGBA{image.NewRGBA(image.Rect(0, 0, 16, 16))}, engine.Timings{}, nil
}

func TestLocalLifecycle(t *testing.T) {
	b := &localEngine{make(chan struct{}), make(chan struct{})}
	client := NewLocalClient(func() (engine.Backend, error) { return b, nil }, nil)
	events := make(chan Event, 32)
	exited := make(chan error, 1)
	client.OnEvent = func(e Event) { events <- e }
	client.OnExit = func(err error) { exited <- err }
	wait := func(want string) Event {
		t.Helper()
		for {
			select {
			case e := <-events:
				if e.Type == EvLog {
					continue
				}
				if e.Type != want {
					t.Fatalf("want %s, got %+v", want, e)
				}
				return e
			case <-time.After(5 * time.Second):
				t.Fatalf("timeout waiting for %s", want)
			}
		}
	}
	send := func(req Request) string {
		t.Helper()
		id, err := client.Send(req)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	if e := wait(EvReady); e.SDCppCommit != "test-version" || client.Pid() != 0 {
		t.Fatal(e)
	}
	send(Request{Type: ReqLoad, Load: &engine.LoadSpec{Architecture: "sd1"}})
	wait(EvLoaded)
	out := t.TempDir()
	id := send(Request{Type: ReqGenerate, Params: &engine.Params{}, OutDir: out})
	if e := wait(EvResult); e.ID != id {
		t.Fatal(e)
	}
	id = send(Request{Type: ReqGenerate, Params: &engine.Params{Prompt: "cancel"}, OutDir: out})
	select {
	case <-b.started:
	case <-time.After(5 * time.Second):
		t.Fatal("job never started")
	}
	send(Request{Type: ReqCancel, Target: id})
	wait(EvCanceled)
	client.Kill()
	client.Kill()
	select {
	case err := <-exited:
		if err != nil || client.Alive() {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker failed to exit")
	}
	select {
	case <-b.unloaded:
	default:
		t.Fatal("exit before unload")
	}
}
