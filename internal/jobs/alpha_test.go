package jobs

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestKeepAlpha(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			a := uint8(255)
			if x < 32 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{200, 10, 10, a})
		}
	}
	writePNG(t, filepath.Join(dir, "in.png"), src)
	out := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for i := range out.Pix {
		out.Pix[i] = 255
	}
	writePNG(t, filepath.Join(dir, "out.png"), out)
	if err := keepAlpha(filepath.Join(dir, "out.png"), filepath.Join(dir, "in.png")); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(filepath.Join(dir, "out.png"))
	got, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, left := got.At(2, 8).RGBA()
	_, _, _, right := got.At(29, 8).RGBA()
	if left != 0 || right != 0xffff {
		t.Fatalf("alpha left %d right %d", left, right)
	}
	// An opaque source leaves the output alone.
	writePNG(t, filepath.Join(dir, "opaque.png"), out)
	if err := keepAlpha(filepath.Join(dir, "out.png"), filepath.Join(dir, "opaque.png")); err != nil {
		t.Fatal(err)
	}
}
