package manifest

import (
	"path/filepath"
	"testing"

	"crucible/internal/engine"
)

func TestExamplesValidate(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.json")
	if len(files) < 4 {
		t.Fatalf("expected at least 4 examples, got %d", len(files))
	}
	for _, f := range files {
		doc, err := Load(f)
		if err != nil {
			t.Fatal(err)
		}
		if issues := Validate(doc, false); issues.HasErrors() {
			t.Errorf("%s:\n%v", f, issues)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.json")
	for _, f := range files {
		doc, _ := Load(f)
		a, _ := Encode(doc.Manifest)
		m, err := Parse(a)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Encode(m)
		if string(a) != string(b) {
			t.Errorf("%s doesn't round-trip", f)
		}
	}
}

func TestTemplatesValidate(t *testing.T) {
	for _, caps := range engine.Capabilities() {
		arch := caps.Key
		m := Template(arch)
		m.ID = "t"
		fillPaths(m)
		raw, _ := Encode(m)
		doc := &Doc{Path: "/tmp/x.json", Raw: raw, Manifest: m}
		if issues := Validate(doc, false); issues.HasErrors() {
			t.Errorf("%s template:\n%v", arch, issues)
		}
	}
}

func TestBadBindListsValidNames(t *testing.T) {
	m := Template("flux-dev")
	m.Inputs[0].Bind = Bind{"nonsense"}
	is := Semantic(m)
	if len(is.Exactly("/inputs/0/bind")) == 0 {
		t.Fatalf("no issue at /inputs/0/bind: %v", is)
	}
}

func TestResolvePath(t *testing.T) {
	if got := ResolvePath("/m", `.\vae\x.safetensors`); got != "/m/vae/x.safetensors" {
		t.Errorf("got %s", got)
	}
	if got := ResolvePath("/m", `D:\models\x.gguf`); got != "D:/models/x.gguf" {
		t.Errorf("got %s", got)
	}
}

func fillPaths(m *Manifest) {
	if m.Components.AudioVAE != nil {
		m.Components.AudioVAE.Path = File("audio.safetensors")
	}
	c := &m.Components
	if c.Model != nil {
		c.Model.Path = File("m.gguf")
	}
	if c.DiffusionModel != nil {
		c.DiffusionModel.Path = File("d.gguf")
	}
	for i := range c.VAE.Items {
		c.VAE.Items[i].Path = File("v.safetensors")
	}
	for i := range c.TextEncoders {
		c.TextEncoders[i].Path = File("te.gguf")
	}
}

func TestPruneEmptyOptional(t *testing.T) {
	m := Template("minimax-h3-image")
	if len(m.Components.TextEncoders) != 1 || m.Components.TextEncoders[0].Role != "llm" {
		t.Fatalf("template encoders %+v", m.Components.TextEncoders)
	}
	m.Components.TextEncoders = append(m.Components.TextEncoders, TextEncoder{Role: "llm_vision", Path: File("")})
	if !PruneEmptyOptional(m) || len(m.Components.TextEncoders) != 1 {
		t.Fatalf("not pruned: %+v", m.Components.TextEncoders)
	}
	m.Components.TextEncoders[0].Path = File("")
	if PruneEmptyOptional(m) {
		t.Fatal("pruned the required llm slot")
	}
}

func TestLocalModelRequirements(t *testing.T) {
	for _, arch := range []string{"chroma", "z-image", "z-image-turbo", "hunyuan-video-1.5", "wan"} {
		t.Run(arch, func(t *testing.T) {
			m := Template(arch)
			fillPaths(m)
			m.Backend = "torch"
			m.Tasks = []string{"edit"}
			m.Components.VAE.Items = nil
			m.Components.TextEncoders = nil
			issues := Semantic(m)
			for _, path := range []string{"/backend", "/tasks", "/components/vae", "/components/text_encoders"} {
				if len(issues.Exactly(path)) == 0 {
					t.Errorf("missing error at %s: %v", path, issues)
				}
			}
		})
	}
}
