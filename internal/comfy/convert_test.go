package comfy

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"crucible/internal/manifest"
)

func convertFile(t *testing.T, name string) *Result {
	t.Helper()
	g, err := Load(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Convert(g, Options{Name: "Test workflow", ModelsDirs: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := manifest.Encode(r.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range manifest.Validate(&manifest.Doc{Path: filepath.Join(t.TempDir(), "m.json"), Manifest: r.Manifest, Raw: raw}, false) {
		if is.Severity == manifest.Error {
			t.Errorf("validation: %s", is)
		}
	}
	return r
}

func input(m *manifest.Manifest, id string) *manifest.Input {
	for i := range m.Inputs {
		if m.Inputs[i].ID == id {
			return &m.Inputs[i]
		}
	}
	return nil
}

func TestAPIHiresLoRA(t *testing.T) {
	r := convertFile(t, "api_hires_lora.json")
	m := r.Manifest
	if m.Architecture != "sdxl" || m.ID != "test-workflow" {
		t.Fatalf("arch %s id %s", m.Architecture, m.ID)
	}
	if !strings.HasSuffix(filepath.ToSlash(m.Components.Model.Path.String()), "checkpoints/SDXL/sd_xl_base_1.0.safetensors") {
		t.Errorf("checkpoint %s", m.Components.Model.Path)
	}
	if l := m.Components.LoRAs; len(l) != 1 || *l[0].DefaultStrength != 0.8 || l[0].ClipStrength == nil || *l[0].ClipStrength != 0.5 {
		t.Errorf("loras %+v", l)
	}
	if m.Fixed["clip_skip"] != 2.0 || m.Fixed["hires_steps"] != 15.0 {
		t.Errorf("fixed %v", m.Fixed)
	}
	for id, want := range map[string]any{"prompt": "a lighthouse at dusk", "negative": "lowres", "sampler": "dpm++2m_sde", "scheduler": "karras",
		"size": "1024x1024", "batch_count": 2.0, "hires": true, "hires_upscaler": "latent_bicubic", "hires_scale": 1.5, "hires_strength": 0.45, "steps": 25.0, "cfg": 6.0} {
		if in := input(m, id); in == nil || in.Default != want {
			t.Errorf("input %s = %v, want %v", id, in, want)
		}
	}
	if len(r.Missing) != 2 {
		t.Errorf("missing %v", r.Missing)
	}
}

func TestUIStagesDetailer(t *testing.T) {
	r := convertFile(t, "ui_stages_detailer.json")
	m := r.Manifest
	if m.Architecture != "sd1" || len(m.Components.LoRAs) != 0 {
		t.Fatalf("arch %s loras %d (the bypassed LoRA must not count)", m.Architecture, len(m.Components.LoRAs))
	}
	if len(m.Stages) != 2 || m.Stages[0].UntilStep != 12 || m.Stages[0].CFGScale != 0 || m.Stages[1].CFGScale != 5.5 || m.Stages[1].SampleMethod != "dpm++2m" || m.Stages[1].UntilStep != 0 {
		t.Errorf("stages %+v", m.Stages)
	}
	if in := input(m, "steps"); in == nil || in.Default != 30.0 {
		t.Errorf("steps from the primitive node: %v", in)
	}
	if in := input(m, "sampler"); in == nil || in.Default != "euler_a" {
		t.Errorf("sampler %v", in)
	}
	if len(m.Detailers) != 1 || len(m.Components.Detectors) != 1 {
		t.Fatalf("detailers %+v", m.Detailers)
	}
	d := m.Detailers[0]
	if d.Detector != "hand_yolov8s" || d.Prompt != "detailed hands" || d.Strength != 0.35 || d.Steps != 12 || d.CFGScale != 6 ||
		d.Confidence != 0.4 || d.Dilate != 8 || d.Size != 512 || d.Padding != 32 || d.NegativePrompt != "" {
		t.Errorf("detailer %+v", d)
	}
	if !strings.HasSuffix(filepath.ToSlash(m.Components.Detectors[0].Path), "ultralytics/bbox/hand_yolov8s.pt") {
		t.Errorf("detector path %s", m.Components.Detectors[0].Path)
	}
	if input(m, "detail_1") == nil {
		t.Error("no detailer switch")
	}
}

func TestUISubgraph(t *testing.T) {
	r := convertFile(t, "ui_subgraph.json")
	m := r.Manifest
	if m.Architecture != "qwen-image" {
		t.Fatalf("arch %s", m.Architecture)
	}
	if in := input(m, "prompt"); in == nil || in.Default != "a red bicycle, studio photo" {
		t.Errorf("prompt from the instance's promoted widget: %v", in.Default)
	}
	if m.Fixed["flow_shift"] != 3.1 {
		t.Errorf("fixed %v", m.Fixed)
	}
	if in := input(m, "size"); in == nil || in.Default != "1328x1328" {
		t.Errorf("size %v", in)
	}
	if len(m.Components.TextEncoders) != 1 || m.Components.TextEncoders[0].Role != "llm" {
		t.Errorf("text encoders %+v", m.Components.TextEncoders)
	}
}

// pngWith writes a PNG with a tEXt chunk.
func pngWith(t *testing.T, key, text string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	data := append([]byte(key+"\x00"), text...)
	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(len(data)))
	chunk.WriteString("tEXt")
	chunk.Write(data)
	_ = binary.Write(&chunk, binary.BigEndian, crc32.ChecksumIEEE(append([]byte("tEXt"), data...)))
	at := 8 + 25 // after the signature and IHDR
	out := append(append(append([]byte{}, b[:at]...), chunk.Bytes()...), b[at:]...)
	p := filepath.Join(t.TempDir(), "wf.png")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPNG(t *testing.T) {
	api, _ := os.ReadFile("testdata/api_hires_lora.json")
	p := pngWith(t, "prompt", string(api))
	if !IsWorkflow(p) {
		t.Fatal("the PNG's workflow isn't recognised")
	}
	g, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.OfType("KSampler")) != 2 {
		t.Fatal("samplers not read from the PNG")
	}
	if IsWorkflow(pngWith(t, "parameters", "a cat")) {
		t.Fatal("a PNG without a workflow passed")
	}
}

func TestNotAWorkflow(t *testing.T) {
	if _, err := Parse([]byte(`{"schema_version": 1, "id": "x"}`)); err == nil {
		t.Fatal("a manifest parsed as a workflow")
	}
	g, err := Parse([]byte(`{"1": {"class_type": "LoadImage", "inputs": {"image": "a.png"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Convert(g, Options{}); err == nil {
		t.Fatal("a workflow without an output converted")
	}
}
