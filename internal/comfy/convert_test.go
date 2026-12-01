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
}

func convertJSON(t *testing.T, js string) *Result {
	t.Helper()
	g, err := Parse([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Convert(g, Options{Name: "partial"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNoSaveNode(t *testing.T) {
	r := convertJSON(t, `{
	  "1": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": "juggernautXL.safetensors"}},
	  "2": {"class_type": "CLIPTextEncode", "inputs": {"text": "a fox", "clip": ["1", 1]}},
	  "3": {"class_type": "CLIPTextEncode", "inputs": {"text": "", "clip": ["1", 1]}},
	  "4": {"class_type": "EmptyLatentImage", "inputs": {"width": 896, "height": 1152, "batch_size": 1}},
	  "5": {"class_type": "KSampler", "inputs": {"seed": 1, "steps": 30, "cfg": 5, "sampler_name": "euler", "scheduler": "normal", "denoise": 1,
	        "model": ["1", 0], "positive": ["2", 0], "negative": ["3", 0], "latent_image": ["4", 0]}},
	  "6": {"class_type": "VAEDecode", "inputs": {"samples": ["5", 0], "vae": ["1", 2]}},
	  "7": {"class_type": "SomeCustomSaver", "inputs": {"image": ["6", 0]}}
	}`)
	m := r.Manifest
	if m.Architecture != "sdxl" || input(m, "steps").Default != 30.0 || input(m, "size").Default != "896x1152" || input(m, "prompt").Default != "a fox" {
		t.Fatalf("arch %s inputs %+v", m.Architecture, m.Inputs)
	}
}

func TestNoDecodeAndUnknownNodes(t *testing.T) {
	r := convertJSON(t, `{
	  "1": {"class_type": "UNETLoader", "inputs": {"unet_name": "flux1-dev.safetensors"}},
	  "2": {"class_type": "DualCLIPLoader", "inputs": {"clip_name1": "clip_l.safetensors", "clip_name2": "t5xxl_fp16.safetensors", "type": "flux"}},
	  "3": {"class_type": "MysteryPatch", "inputs": {"model": ["1", 0]}},
	  "4": {"class_type": "CLIPTextEncode", "inputs": {"text": "a castle", "clip": ["2", 0]}},
	  "5": {"class_type": "EmptySD3LatentImage", "inputs": {"width": 1024, "height": 768, "batch_size": 1}},
	  "6": {"class_type": "KSampler", "inputs": {"seed": 1, "steps": 24, "cfg": 1, "sampler_name": "euler", "scheduler": "simple", "denoise": 1,
	        "model": ["3", 0], "positive": ["4", 0], "negative": ["4", 0], "latent_image": ["5", 0]}},
	  "7": {"class_type": "LatentToSomewhere", "inputs": {"samples": ["6", 0]}}
	}`)
	m := r.Manifest
	if m.Architecture != "flux-dev" || m.Components.DiffusionModel == nil || input(m, "steps").Default != 24.0 || input(m, "size").Default != "1024x768" {
		t.Fatalf("arch %s inputs %+v", m.Architecture, m.Inputs)
	}
	if len(m.Components.TextEncoders) != 2 {
		t.Errorf("text encoders %+v", m.Components.TextEncoders)
	}
}

func TestLoadersOnly(t *testing.T) {
	r := convertJSON(t, `{
	  "1": {"class_type": "UNETLoader", "inputs": {"unet_name": "qwen_image_fp8.safetensors"}},
	  "2": {"class_type": "CLIPLoader", "inputs": {"clip_name": "qwen_2.5_vl_7b.safetensors", "type": "qwen_image"}},
	  "3": {"class_type": "VAELoader", "inputs": {"vae_name": "qwen_image_vae.safetensors"}},
	  "4": {"class_type": "LoraLoaderModelOnly", "inputs": {"lora_name": "lightning.safetensors", "strength_model": 1, "model": ["1", 0]}},
	  "5": {"class_type": "CLIPTextEncode", "_meta": {"title": "Positive"}, "inputs": {"text": "a poster", "clip": ["2", 0]}},
	  "6": {"class_type": "CLIPTextEncode", "_meta": {"title": "Negative Prompt"}, "inputs": {"text": "blurry", "clip": ["2", 0]}}
	}`)
	m := r.Manifest
	if m.Architecture != "qwen-image" || len(m.Components.LoRAs) != 1 || m.Components.VAE.Items == nil {
		t.Fatalf("arch %s components %+v", m.Architecture, m.Components)
	}
	if input(m, "prompt").Default != "a poster" || input(m, "negative").Default != "blurry" {
		t.Errorf("prompts %v / %v", input(m, "prompt").Default, input(m, "negative").Default)
	}
	if len(r.Notes) == 0 {
		t.Error("no note that the workflow has no sampler")
	}
	// Nothing at all still gives a manifest to fill in.
	r = convertJSON(t, `{"1": {"class_type": "LoadImage", "inputs": {"image": "a.png"}}}`)
	if r.Manifest == nil {
		t.Fatal("no manifest")
	}
}

func TestGroupNodeAndPipe(t *testing.T) {
	r := convertJSON(t, `{
	  "nodes": [
	    {"id": 1, "type": "workflow>Loaders", "mode": 0, "inputs": [], "outputs": [{"type": "BASIC_PIPE"}],
	     "widgets_values": ["SDXL/base.safetensors", "a lake at dawn", "jpeg artifacts"]},
	    {"id": 2, "type": "FromBasicPipe", "mode": 0, "inputs": [{"name": "basic_pipe", "type": "BASIC_PIPE", "link": 1}],
	     "outputs": [{"type": "MODEL"}, {"type": "CLIP"}, {"type": "VAE"}, {"type": "CONDITIONING"}, {"type": "CONDITIONING"}]},
	    {"id": 3, "type": "EmptyLatentImage", "mode": 0, "inputs": [], "outputs": [{"type": "LATENT"}], "widgets_values": [1024, 1024, 1]},
	    {"id": 4, "type": "KSampler", "mode": 0,
	     "inputs": [{"name": "model", "type": "MODEL", "link": 2}, {"name": "positive", "type": "CONDITIONING", "link": 3},
	                {"name": "negative", "type": "CONDITIONING", "link": 4}, {"name": "latent_image", "type": "LATENT", "link": 5}],
	     "outputs": [{"type": "LATENT"}], "widgets_values": [3, "fixed", 28, 6.5, "dpmpp_2m", "karras", 1]}
	  ],
	  "links": [[1, 1, 0, 2, 0, "BASIC_PIPE"], [2, 2, 0, 4, 0, "MODEL"], [3, 2, 3, 4, 1, "CONDITIONING"], [4, 2, 4, 4, 2, "CONDITIONING"], [5, 3, 0, 4, 3, "LATENT"]],
	  "extra": {"groupNodes": {"Loaders": {
	    "nodes": [
	      {"index": 0, "type": "CheckpointLoaderSimple", "inputs": [], "outputs": [{"type": "MODEL"}, {"type": "CLIP"}, {"type": "VAE"}], "widgets_values": ["other.safetensors"]},
	      {"index": 1, "type": "CLIPTextEncode", "inputs": [{"name": "clip", "type": "CLIP"}], "outputs": [{"type": "CONDITIONING"}], "widgets_values": [""]},
	      {"index": 2, "type": "CLIPTextEncode", "inputs": [{"name": "clip", "type": "CLIP"}], "outputs": [{"type": "CONDITIONING"}], "widgets_values": [""]},
	      {"index": 3, "type": "ToBasicPipe", "inputs": [{"name": "model"}, {"name": "clip"}, {"name": "vae"}, {"name": "positive"}, {"name": "negative"}],
	       "outputs": [{"type": "BASIC_PIPE"}]}
	    ],
	    "links": [[0, 1, 1, 0, 1, "CLIP"], [0, 1, 2, 0, 1, "CLIP"], [0, 0, 3, 0, 1, "MODEL"], [0, 1, 3, 1, 1, "CLIP"],
	              [0, 2, 3, 2, 1, "VAE"], [1, 0, 3, 3, 3, "CONDITIONING"], [2, 0, 3, 4, 4, "CONDITIONING"]]
	  }}}
	}`)
	m := r.Manifest
	if !strings.HasSuffix(filepath.ToSlash(m.Components.Model.Path.String()), "SDXL/base.safetensors") || m.Architecture != "sdxl" {
		t.Fatalf("model %s arch %s", m.Components.Model.Path, m.Architecture)
	}
	for id, want := range map[string]any{"prompt": "a lake at dawn", "negative": "jpeg artifacts", "steps": 28.0, "sampler": "dpm++2m"} {
		if in := input(m, id); in == nil || in.Default != want {
			t.Errorf("%s = %v, want %v", id, in.Default, want)
		}
	}
}
