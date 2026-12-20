//go:build integration

package sdcpp

import (
	"testing"

	"crucible/internal/engine"
)

// Exercise the pinned library's real option setters without model weights.
func TestGenerationOptions(t *testing.T) {
	if err := open(); err != nil {
		t.Fatal(err)
	}
	if err := CheckOptions(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		arch  string
		image string
	}{
		{"image", "sdxl", ""},
		{"z-image", "z-image", ""},
		{"z-image-turbo", "z-image-turbo", ""},
		{"chroma", "chroma", ""},
		{"txt2vid", "wan", ""},
		{"img2vid", "wan", "../../../assets/icon.png"},
		{"hunyuan", "hunyuan-video-1.5", "../../../assets/icon.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := engine.Params{Prompt: "Clouds", Width: 256, Height: 256, Seed: 42, SampleMethod: "euler", SampleSteps: 10, CFGScale: 6, InitImage: tc.image, BatchCount: 1}
			caps, _ := engine.Lookup(tc.arch)
			if caps.Video {
				p.VideoFrames, p.FPS, p.FlowShift = 33, 16, 3
			}
			if tc.arch == "hunyuan-video-1.5" {
				p.Width, p.Height = 1280, 720
			}
			g, err := generationOptions(p, caps, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer g.free()
			if (g.inputs.init != nil) != (tc.image != "") {
				t.Fatal("unexpected input tensor")
			}
		})
	}
}
