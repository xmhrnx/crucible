package pyworker

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crucible/internal/engine"
	"crucible/internal/worker"
)

// mlxWorker runs crucible_mlx against the stand-in mflux in testdata, so
// the protocol, the parameter mapping and cancel are checked without MLX.
type mlxWorker struct {
	t      *testing.T
	cmd    *exec.Cmd
	in     *json.Encoder
	events chan worker.Event
	log    string
}

func startMLXWorker(t *testing.T, stepDelay string) *mlxWorker {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 isn't installed")
	}
	fake, _ := filepath.Abs("testdata/fake_mflux")
	here, _ := filepath.Abs(".")
	w := &mlxWorker{t: t, events: make(chan worker.Event, 256), log: filepath.Join(t.TempDir(), "calls.jsonl")}
	w.cmd = exec.Command(py, "-u", "-m", "crucible_mlx", "--version", "test")
	w.cmd.Env = append(os.Environ(), "PYTHONPATH="+fake+string(os.PathListSeparator)+here,
		"FAKE_MFLUX_LOG="+w.log, "FAKE_MFLUX_STEP="+stepDelay)
	stdin, _ := w.cmd.StdinPipe()
	stdout, _ := w.cmd.StdoutPipe()
	w.cmd.Stderr = os.Stderr
	if err := w.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); w.cmd.Process.Kill(); w.cmd.Wait() })
	w.in = json.NewEncoder(stdin)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			var ev worker.Event
			if json.Unmarshal(sc.Bytes(), &ev) == nil {
				w.events <- ev
			}
		}
		close(w.events)
	}()
	return w
}

func (w *mlxWorker) send(r worker.Request) {
	if err := w.in.Encode(r); err != nil {
		w.t.Fatal(err)
	}
}

// until reads events up to one of the given type for the request.
func (w *mlxWorker) until(id, typ string) []worker.Event {
	w.t.Helper()
	var seen []worker.Event
	timeout := time.After(20 * time.Second)
	for {
		select {
		case ev, ok := <-w.events:
			if !ok {
				w.t.Fatalf("worker exited waiting for %s; saw %+v", typ, seen)
			}
			seen = append(seen, ev)
			if ev.Type == worker.EvError {
				w.t.Fatalf("worker error: %s", ev.Msg)
			}
			if ev.ID == id && ev.Type == typ {
				return seen
			}
		case <-timeout:
			w.t.Fatalf("timed out waiting for %s; saw %+v", typ, seen)
		}
	}
}

func (w *mlxWorker) calls() []map[string]any {
	data, _ := os.ReadFile(w.log)
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

func TestMLXWorker(t *testing.T) {
	w := startMLXWorker(t, "0")
	w.send(worker.Request{ID: "h", Type: worker.ReqHello, Protocol: worker.ProtocolVersion})
	ready := w.until("h", worker.EvReady)
	if ev := ready[len(ready)-1]; ev.Backend != "mlx" || !ev.CanCancel {
		t.Fatalf("ready %+v", ev)
	}
	folder := t.TempDir()
	for _, sub := range []string{"transformer", "vae", "text_encoder"} {
		if err := os.Mkdir(filepath.Join(folder, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, sub, "0.safetensors"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w.send(worker.Request{ID: "l", Type: worker.ReqLoad, Load: &engine.LoadSpec{Architecture: "flux-dev",
		Files: map[string][]string{"model": {folder}}, Options: engine.Options{Quantize: 4}}})
	w.until("l", worker.EvLoaded)

	out := t.TempDir()
	clip := 0.5
	params := engine.Params{Prompt: "a fox", NegativePrompt: "blurry", SampleSteps: 3, Guidance: 2.5, Width: 512, Height: 768, Seed: 7, BatchCount: 2,
		LoRAs: []engine.LoRA{{Path: "/l/style.safetensors", Strength: 0.8, ClipStrength: &clip}}}
	w.send(worker.Request{ID: "g", Type: worker.ReqGenerate, Params: &params, OutDir: out})
	evs := w.until("g", worker.EvResult)
	res := evs[len(evs)-1]
	if len(res.Paths) != 2 {
		t.Fatalf("result %+v", res)
	}
	steps := 0
	for _, ev := range evs {
		if ev.Type == worker.EvProgress && ev.Phase == "sample" && ev.Step > 0 {
			steps++
		}
	}
	if steps != 6 {
		t.Errorf("%d sampling progress events, want 6", steps)
	}
	calls := w.calls()
	// Built without LoRAs at load, again with the job's LoRA, then two images.
	if len(calls) != 4 {
		t.Fatalf("calls %+v", calls)
	}
	first, second := calls[0]["kwargs"].(map[string]any), calls[1]["kwargs"].(map[string]any)
	if first["model_path"] != folder || first["quantize"] != 4.0 || calls[0]["model_name"] != "black-forest-labs/FLUX.1-dev" {
		t.Errorf("load %+v", calls[0])
	}
	if paths, _ := second["lora_paths"].([]any); len(paths) != 1 || paths[0] != "/l/style.safetensors" {
		t.Errorf("lora rebuild %+v", second)
	}
	gen := calls[2]["kwargs"].(map[string]any)
	if gen["prompt"] != "a fox" || gen["guidance"] != 2.5 || gen["width"] != 512.0 || gen["height"] != 768.0 ||
		gen["num_inference_steps"] != 3.0 || gen["seed"] != 7.0 || gen["negative_prompt"] != nil {
		t.Errorf("generate %+v", gen)
	}
	if calls[3]["kwargs"].(map[string]any)["seed"] != 8.0 {
		t.Errorf("second image's seed %+v", calls[3])
	}
	warned := false
	for _, ev := range evs {
		warned = warned || (ev.Type == worker.EvLog && strings.Contains(ev.Msg, "no negative prompt"))
	}
	if !warned {
		t.Error("no warning that FLUX.1 ignores the negative prompt")
	}
}

func TestMLXWorkerKontextAndCancel(t *testing.T) {
	w := startMLXWorker(t, "0.2")
	w.send(worker.Request{ID: "l", Type: worker.ReqLoad, Load: &engine.LoadSpec{Architecture: "flux-kontext"}})
	w.until("l", worker.EvLoaded)
	params := engine.Params{Prompt: "make it night", SampleSteps: 50, RefImages: []string{"/in/a.png"}, Seed: 1}
	w.send(worker.Request{ID: "g", Type: worker.ReqGenerate, Params: &params, OutDir: t.TempDir()})
	for {
		ev := <-w.events
		if ev.ID == "g" && ev.Type == worker.EvProgress && ev.Step >= 2 {
			break
		}
	}
	w.send(worker.Request{ID: "c", Type: worker.ReqCancel, Target: "g"})
	w.until("g", worker.EvCanceled)
	calls := w.calls()
	gen := calls[len(calls)-1]["kwargs"].(map[string]any)
	if calls[0]["model_name"] != "black-forest-labs/FLUX.1-Kontext-dev" || gen["image_path"] != "/in/a.png" {
		t.Errorf("kontext %+v", calls)
	}
	// The worker takes the next job after a cancel.
	params.SampleSteps = 2
	w.send(worker.Request{ID: "g2", Type: worker.ReqGenerate, Params: &params, OutDir: t.TempDir()})
	w.until("g2", worker.EvResult)
}

// A Qwen Image 2.1 folder loads with the 2.1 classes even when the
// manifest names the first Qwen Image Edit (whose VAE layout differs).
func TestMLXWorkerDetectsQwen21Folder(t *testing.T) {
	w := startMLXWorker(t, "0")
	w.send(worker.Request{ID: "h", Type: worker.ReqHello, Protocol: worker.ProtocolVersion})
	w.until("h", worker.EvReady)
	folder := t.TempDir()
	for _, sub := range []string{"transformer", "vae", "text_encoder"} {
		if err := os.Mkdir(filepath.Join(folder, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, sub, "0.safetensors"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(folder, "model_index.json"), []byte(`{"_class_name": "QwenImage21Pipeline"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w.send(worker.Request{ID: "l", Type: worker.ReqLoad, Load: &engine.LoadSpec{Architecture: "qwen-image-edit",
		Files: map[string][]string{"diffusion_model": {folder}}, Options: engine.Options{MLXModel: "qwen-image-edit"}}})
	evs := w.until("l", worker.EvLoaded)
	calls := w.calls()
	if calls[0]["built"] != "QwenImage21Edit" || calls[0]["model_name"] != "Qwen/Qwen-Image-2.1" {
		t.Errorf("built %+v", calls[0])
	}
	warned := false
	for _, ev := range evs {
		warned = warned || (ev.Type == worker.EvLog && strings.Contains(ev.Msg, "holds qwen-image-2.1"))
	}
	if !warned {
		t.Error("no note that the folder's model overrides mlx_model")
	}
}
