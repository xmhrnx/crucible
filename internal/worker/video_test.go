package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"crucible/internal/engine"
)

type clipBackend struct{ engine.Backend }

func (clipBackend) Generate(_ context.Context, p engine.Params, cb engine.Callbacks) ([]*image.RGBA, engine.Timings, error) {
	data := make([]byte, p.Width*p.Height*p.VideoFrames*3)
	return nil, engine.Timings{}, cb.Video(p.FPS, bytes.NewReader(data), nil)
}

func TestWorkerVideo(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	var events bytes.Buffer
	s := server{b: clipBackend{}, out: json.NewEncoder(&events)}
	dir := t.TempDir()
	p := engine.Params{VideoFrames: 5, FPS: 16, Width: 64, Height: 32, Seed: 42}
	s.generate(t.Context(), Request{ID: "video", OutDir: dir, Params: &p})
	var ev Event
	if err := json.Unmarshal(events.Bytes(), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Type != EvResult || len(ev.Paths) != 1 || ev.Seed != p.Seed || filepath.Ext(ev.Paths[0]) != ".mp4" {
		t.Fatalf("unexpected result: %+v", ev)
	}
	out, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_name,width,height,nb_frames,r_frame_rate", "-of", "default=nw=1", ev.Paths[0]).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v: %s", err, out)
	}
	for _, field := range []string{"codec_name=h264", "width=64", "height=32", "nb_frames=5", "r_frame_rate=16/1"} {
		if !strings.Contains(string(out), field) {
			t.Errorf("missing %q in %s", field, out)
		}
	}
}

func TestCanceledVideoRemovesPartial(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	if _, err := encodeMP4(ctx, dir, 32, 32, 16, bytes.NewReader(nil), nil); err == nil {
		t.Fatal("canceled encode succeeded")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("partial file: %v %v", files, err)
	}
}

func TestStereoMP4(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	dir := t.TempDir()
	rgb := bytes.NewReader(make([]byte, 64*32*3*24))
	pcm := bytes.NewReader(make([]byte, 32000*2*4))
	path, err := encodeMP4(t.Context(), dir, 64, 32, 24, rgb, &engine.Soundtrack{Rate: 32000, PCM: pcm})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-show_entries", "stream=codec_name,channels,sample_rate,nb_frames,duration", "-of", "default=nw=1", path).CombinedOutput()
	if err != nil {
		t.Fatalf("probe: %v %s", err, out)
	}
	for _, want := range []string{"codec_name=h264", "nb_frames=24", "codec_name=aac", "channels=2", "sample_rate=32000"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("missing %s: %s", want, out)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("unexpected files %v: %v", files, err)
	}
	t.Log(string(out))
}
