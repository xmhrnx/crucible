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
	for _, tc := range []struct {
		name  string
		video bool
		image string
	}{
		{"image", false, ""},
		{"txt2vid", true, ""},
		{"img2vid", true, "../../../assets/icon.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := engine.Params{Prompt: "Clouds", Width: 256, Height: 256, Seed: 42, SampleMethod: "euler", SampleSteps: 10, CFGScale: 6, InitImage: tc.image, BatchCount: 1}
			if tc.video {
				p.VideoFrames, p.FPS, p.FlowShift = 33, 16, 3
			}
			g, err := generationOptions(p, tc.video, 0)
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
