package jobs

import (
	"errors"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/settings"
	"crucible/internal/worker"
)

func TestEngineChangeWaitsForJob(t *testing.T) {
	opened := make(chan struct{})
	defer close(opened)
	client := worker.NewLocalClient(func() (engine.Backend, error) {
		<-opened
		return nil, errors.New("test finished")
	}, func(func()) {})
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	defer client.Kill()
	j := &Job{Status: Running}
	r := &Runner{Client: client, Settings: &settings.Settings{}, workerBackend: "torch-gguf", State: WorkerReady, Current: j, Loaded: &Loaded{}}
	r.EngineChanged("sdcpp")
	if r.restartWhenIdle {
		t.Fatal("restarted unrelated worker")
	}
	r.EngineChanged("torch")
	if !r.restartWhenIdle || r.Current != j || r.Loaded == nil || r.State != WorkerReady {
		t.Fatal("update interrupted generation")
	}
	r.Current = nil
	r.pump()
	if r.restartWhenIdle || r.Loaded != nil || r.State != WorkerStarting {
		t.Fatal("worker didn't switch between jobs")
	}
}

func TestWaitingEngineIsIndependent(t *testing.T) {
	r := &Runner{installing: "mlx", State: WorkerStarting}
	r.EngineReady("sdcpp", nil)
	if r.installing != "mlx" || r.State != WorkerStarting {
		t.Fatal("sd.cpp install woke the MLX queue")
	}
}
