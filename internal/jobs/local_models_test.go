package jobs

import (
	"testing"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

func TestLocalModelPlans(t *testing.T) {
	for _, tc := range []struct {
		arch                         string
		width, height, steps, frames int
		cfg                          float64
	}{
		{"chroma", 1024, 1024, 20, 0, 4},
		{"z-image", 1024, 1024, 20, 0, 5},
		{"z-image-turbo", 1024, 1024, 8, 0, 1},
		{"hunyuan-video-1.5", 1280, 720, 20, 33, 6},
	} {
		t.Run(tc.arch, func(t *testing.T) {
			doc, err := manifest.Load("../../examples/" + tc.arch + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if issues := manifest.Validate(doc, false); issues.HasErrors() {
				t.Fatal(issues)
			}
			values := Defaults(doc.Manifest)
			values["prompt"] = "Clouds"
			planned, _, err := Plan(doc, values)
			if err != nil {
				t.Fatal(err)
			}
			if len(planned) != 1 {
				t.Fatalf("got %d jobs", len(planned))
			}
			check := func(p engine.Params) {
				t.Helper()
				if p.Width != tc.width || p.Height != tc.height || p.SampleSteps != tc.steps || p.VideoFrames != tc.frames || p.CFGScale != tc.cfg || p.SampleMethod != "euler" {
					t.Errorf("unexpected parameters: %+v", p)
				}
			}
			check(planned[0].Params)
			wizard := manifest.Template(tc.arch)
			p, err := Resolve(wizard, ".", Defaults(wizard), nil, 1)
			if err != nil {
				t.Fatal(err)
			}
			check(p)
		})
	}
}

func TestVideoDimensions(t *testing.T) {
	p := engine.Params{Width: 1280, Height: 720, VideoFrames: 33, FPS: 16}
	wan, _ := engine.Lookup("wan")
	hunyuan, _ := engine.Lookup("hunyuan-video-1.5")
	if err := p.ValidateVideo(wan); err == nil {
		t.Fatal("Wan accepted a dimension not divisible by 32")
	}
	if err := p.ValidateVideo(hunyuan); err != nil {
		t.Fatal(err)
	}
	p.Height++
	if err := p.ValidateVideo(hunyuan); err == nil {
		t.Fatal("HunyuanVideo accepted a dimension not divisible by 16")
	}
}
