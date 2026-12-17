package store

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestImageCacheBudget(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for i := range 6 {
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

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	png.Encode(f, img)
	f.Close()
}

// One decode serves every size asked for; a later cache reads the
// thumbnail from disk without decoding the file.
func TestImageCacheSizesAndDisk(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "photo.png")
	writePNG(t, src, 800, 600)
	disk := filepath.Join(dir, "thumbs")

	posted := make(chan func(), 8)
	c := NewImageCache(func(fn func()) { posted <- fn }, 100)
	c.SetDiskCache(disk)
	c.workers = 1
	c.mu.Lock() // queue both sizes before the worker starts
	c.running = c.workers
	c.mu.Unlock()
	c.Thumb(src, 256)
	c.Thumb(src, 128)
	c.mu.Lock()
	if len(c.queue) != 1 || len(c.queue[0].sides) != 2 {
		t.Fatalf("both sizes should share one decode, queue %+v", c.queue)
	}
	c.running = 1
	c.mu.Unlock()
	go c.work()
	(<-posted)()
	if img := c.Thumb(src, 256); img == nil || img.Bounds().Dx() != 256 {
		t.Fatalf("256 thumb: %v", img)
	}
	if img := c.Thumb(src, 128); img == nil || img.Bounds().Dx() != 128 {
		t.Fatalf("128 thumb: %v", img)
	}
	files, _ := os.ReadDir(disk)
	if len(files) != 2 {
		t.Fatalf("disk cache holds %d files, want 2", len(files))
	}

	// A new cache, with the file's bytes garbled but its size and time
	// kept: only the disk copy can give the thumbnail.
	st, _ := os.Stat(src)
	if err := os.WriteFile(src, make([]byte, st.Size()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(src, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	c2 := NewImageCache(func(fn func()) { posted <- fn }, 100)
	c2.SetDiskCache(disk)
	c2.Thumb(src, 256)
	(<-posted)()
	if img := c2.Thumb(src, 256); img == nil || img.Bounds().Dx() != 256 {
		t.Fatalf("from disk: %v, err %v", img, c2.entries[key(src, 256)].err)
	}
}

// A queued decode nobody asked for again in a while is skipped, and
// asked for again when the image is shown again.
func TestImageCacheSkipsStale(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.png")
	writePNG(t, src, 64, 64)
	posted := make(chan func(), 8)
	c := NewImageCache(func(fn func()) { posted <- fn }, 100)
	c.mu.Lock()
	c.running = c.workers // hold the workers back
	c.mu.Unlock()
	c.Thumb(src, 32)
	c.mu.Lock()
	c.queue[0].wanted = time.Now().Add(-time.Minute)
	c.running = 1
	c.mu.Unlock()
	go c.work()
	(<-posted)()
	e := c.entries[key(src, 32)]
	if e.img != nil || e.loading {
		t.Fatalf("a stale decode should store nothing and allow a new request: %+v", e)
	}
	c.Thumb(src, 32)
	(<-posted)()
	if c.Thumb(src, 32) == nil {
		t.Fatal("asked again, the image should load")
	}
}

func TestCancelQueuedThumbnail(t *testing.T) {
	posted := make(chan func(), 4)
	c := NewImageCache(func(fn func()) { posted <- fn }, 3)
	c.running = c.workers // Hold the workers back while scrolling.
	path := filepath.Join(t.TempDir(), "photo.png")
	writePNG(t, path, 128, 96)
	c.Thumb(path, 32)
	c.Thumb(path, 64)
	c.CancelThumb(path, 32)
	if len(c.queue) != 1 || len(c.queue[0].sides) != 1 || !c.queue[0].sides[64] || c.entries[key(path, 32)] != nil {
		t.Fatal("cancel must drop only the offscreen size")
	}
	c.CancelThumb(path, 64)
	if len(c.queue) != 0 || len(c.pending) != 0 || len(c.entries) != 0 {
		t.Fatal("scrolled-past thumbnails still queued")
	}
	c.running = 0
	c.Thumb(path, 32)
	(<-posted)()
	if img := c.Thumb(path, 32); img == nil || img.Bounds().Dx() != 32 {
		t.Fatal("returning to the thumbnail did not load it")
	}
}

func TestThumbnailRecoversWhenFileAppears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	posted := make(chan func(), 1)
	c := NewImageCache(func(fn func()) { posted <- fn }, 4)
	c.Thumb(path, 32)
	(<-posted)()
	if c.ThumbErr(path, 32) == nil || c.Err(path) != nil {
		t.Fatal("thumbnail error should be specific to the requested size")
	}
	writePNG(t, path, 64, 32)
	c.entries[key(path, 32)].checked = time.Time{}
	c.Thumb(path, 32)
	if c.ThumbErr(path, 32) != nil {
		t.Fatal("retry should show loading state")
	}
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("recovered thumbnail was not requested")
	}
	if c.Thumb(path, 32) == nil || c.ThumbErr(path, 32) != nil {
		t.Fatal("repaired thumbnail did not load")
	}
}
