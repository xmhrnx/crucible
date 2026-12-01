package store

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestImageCacheBudget(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for i := 0; i < 6; i++ {
		p := filepath.Join(dir, string(rune('a'+i))+".png")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, image.NewRGBA(image.Rect(0, 0, 100, 100)))
		f.Close()
		paths = append(paths, p)
	}
	posted := make(chan func(), len(paths))
	c := NewImageCache(func(fn func()) { posted <- fn }, 100)
	c.budget = 3 * 100 * 100 * 4
	for _, p := range paths {
		c.Get(p)
	}
	for range paths {
		(<-posted)()
	}
	if c.Bytes() > c.budget || len(c.entries) > 3 {
		t.Fatalf("over budget: %d bytes, %d entries", c.Bytes(), len(c.entries))
	}
	if c.Get(paths[5]) == nil {
		t.Fatal("the newest image was evicted")
	}
}
