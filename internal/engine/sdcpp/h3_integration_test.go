//go:build integration

package sdcpp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"crucible/internal/engine"
)

func TestH3ReferenceOptions(t *testing.T) {
	if err := open(); err != nil {
		t.Fatal(err)
	}
	const picture = "../../../assets/icon.png"
	p := engine.Params{Width: 256, Height: 256, VideoFrames: 22, FPS: 24, FlowShift: 12, InitImage: picture, EndImage: picture, Prompt: "clouds", CFGScale: 1, SampleSteps: 20, SampleMethod: "euler"}
	caps, _ := engine.Lookup("minimax-h3")
	g, err := generationOptions(p, caps, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.owned) != 2 {
		t.Fatal("missing keyframe")
	}
	g.free()
	dir := t.TempDir()
	clip, track := filepath.Join(dir, "clip.mp4"), filepath.Join(dir, "reference.wav")
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=64x32:rate=30:duration=1", "-f", "lavfi", "-i", "sine=frequency=450:duration=1", "-c:v", "libx264", "-c:a", "aac", clip, "-map", "1:a", track)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, out)
	}
	p.InitImage, p.EndImage = "", ""
	p.RefImages = []string{picture}
	frames := t.TempDir()
	img, err := os.ReadFile(picture)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		if err := os.WriteFile(filepath.Join(frames, fmt.Sprintf("frame%d.png", i)), img, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p.RefVideos = []string{clip, clip, frames}
	p.RefVideoAudio = []string{track}
	p.RefAudios = []string{track}
	caps, _ = engine.Lookup("minimax-h3-ref2va")
	g, err = generationOptions(p, caps, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer g.free()
	if err := g.addMedia(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if len(g.owned) != 7 {
		t.Fatalf("got %d tensors, want image, two videos with sound, a frame folder and independent audio", len(g.owned))
	}
}
