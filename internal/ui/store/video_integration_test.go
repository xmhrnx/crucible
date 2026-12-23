//go:build integration

package store

import (
	"image"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVideoPoster(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "generated clip.mp4")
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "color=red:s=64x32:r=5:d=1", "-c:v", "libx264", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("encoding fixture: %v: %s", err, out)
	}
	poster, err := videoPoster(path, 16)
	if err != nil {
		t.Fatal(err)
	}
	if got := poster.Bounds().Size(); got != image.Pt(16, 8) {
		t.Fatalf("FFmpeg returned a %v poster, want 16×8", got)
	}
	cache := NewImageCache(nil, 5)
	cache.disk = t.TempDir()
	s := stamp(path)
	images, _, err := cache.load(&decodeRequest{path: path, stamp: s}, []int{32, DisplaySide})
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range []int{32, DisplaySide} {
		img := images[side]
		r, g, b, _ := img.At(0, 0).RGBA()
		if r < 60000 || g > 1000 || b > 1000 || img.Bounds().Dx() != min(side, 64) || img.Bounds().Dy() != min(side, 64)/2 {
			t.Errorf("unexpected poster: %v, RGB(%d,%d,%d)", img.Bounds(), r, g, b)
		}
		if cached := cache.readDisk(path, s, side); cached == nil || cached.Bounds() != img.Bounds() {
			t.Errorf("no matching disk cache entry at side %d", side)
		}
	}
}
