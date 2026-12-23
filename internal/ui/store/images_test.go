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

func TestScaleToReusesOnlyPackedRGBA(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 120, 80))
	got, scaled := scaleTo(src, DisplaySide)
	if got != src || scaled {
		t.Fatal("unscaled RGB output should share the decoder's pixels")
	}
	crop := src.SubImage(image.Rect(0, 0, 120, 40)).(*image.RGBA)
	if got, _ := scaleTo(crop, DisplaySide); got == crop || cap(got.Pix) != 120*40*4 {
		t.Fatal("a crop should not keep the full source alive")
	}
}

func TestInFlightStageAndThumbnail(t *testing.T) {
	c := NewImageCache(nil, 8)
	path := filepath.Join(t.TempDir(), "photo.png")
	writePNG(t, path, 96, 64)
	// Reproduce a request from the strip after the worker has taken the
	// stage request, before it finishes decoding the same file.
	r := &decodeRequest{path: path, stamp: stamp(path), active: true, sides: map[int]bool{}}
	c.pending[path] = r
	c.Thumb(path, 32)
	c.Thumb(path, 16)
	c.CancelThumb(path, 16)
	if len(c.queue) != 0 || !r.sides[32] || r.sides[16] {
		t.Fatal("expected only the wanted thumbnail on the running decode")
	}
	imgs, sides, err := c.load(r, []int{DisplaySide})
	if err != nil || len(sides) != 2 || len(c.pending) != 0 {
		t.Fatalf("load: sides %v, pending %d, error %v", sides, len(c.pending), err)
	}
	if imgs[DisplaySide].Bounds().Dx() != 96 || imgs[32].Bounds().Dx() != 32 || imgs[32].Transparent || imgs[DisplaySide].Transparent {
		t.Fatal("expected two opaque frames from the same source")
	}
}

func TestTransparentFrameOnDisk(t *testing.T) {
	c := NewImageCache(nil, 4)
	c.disk = t.TempDir()
	frame := newFrame(image.NewRGBA(image.Rect(0, 0, 8, 8)))
	c.writeDisk("alpha", "1", 8, frame)
	got := c.readDisk("alpha", "1", 8)
	if !frame.Transparent || got == nil || !got.Transparent {
		t.Fatal("a cached frame must preserve its transparent background")
	}
}

func TestGridSideFitsVisibleThumbnails(t *testing.T) {
	c := NewImageCache(nil, 300)
	for _, maxSide := range []int{320, 768} {
		if side := c.GridSide(8, 0, maxSide); side != maxSide {
			t.Fatalf("small grid size %d, want %d", side, maxSide)
		}
		side := c.GridSide(220, maxSide, maxSide)
		if int64(220*side*side*4) > c.budget/2 {
			t.Fatal("visible thumbnails would evict each other")
		}
		if c.GridSide(200, side, maxSide) != side {
			t.Fatal("scrolling by a row changed the thumbnail size")
		}
	}
}

func TestStageMemoryWithRecentStrip(t *testing.T) {
	c := NewImageCache(nil, 300)
	// Reuse the fixture pixels. The cache accounts for each entry by
	// its dimensions, as it would for different generated outputs.
	full := newFrame(image.NewRGBA(image.Rect(0, 0, DisplaySide, DisplaySide)))
	thumb := newFrame(image.NewRGBA(image.Rect(0, 0, 160, 160)))
	for i := range 25 {
		path := string(rune('a' + i))
		for _, side := range []int{DisplaySide, 160} {
			c.tick++
			c.entries[key(path, side)] = &cached{loading: true, used: c.tick, checked: time.Now()}
		}
		c.done(path, []int{DisplaySide, 160}, map[int]*Frame{DisplaySide: full, 160: thumb}, nil, false)
		for j := range i + 1 {
			if c.Thumb(string(rune('a'+j)), 160) == nil {
				t.Fatalf("visible thumbnail %d evicted at output %d", j, i)
			}
		}
		if c.Bytes() > 64<<20 || c.entries[key(path, DisplaySide)] == nil {
			t.Fatalf("stage at output %d: %d bytes", i, c.Bytes())
		}
	}
}
