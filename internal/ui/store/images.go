package store

import (
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // decode JPEG
	_ "image/png"  // decode PNG
	"os"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode WebP
)

// ImageCache decodes images off the UI goroutine and keeps them for the
// view. Get returns nil until the image is ready, then the view is redrawn.
// It holds at most limit images and budget bytes of pixels, dropping the
// least recently shown first.
type ImageCache struct {
	post    func(func())
	entries map[string]*cached
	limit   int
	budget  int64
	bytes   int64
	tick    uint64
}

type cached struct {
	img     image.Image
	err     error
	loading bool
	stamp   string
	size    int64
	used    uint64
}

// imageBudget is the decoded pixels the UI keeps: a few dozen full-screen
// images or several hundred thumbnails.
const imageBudget = 512 << 20

// NewImageCache keeps at most limit decoded images.
func NewImageCache(post func(func()), limit int) *ImageCache {
	return &ImageCache{post: post, entries: map[string]*cached{}, limit: limit, budget: imageBudget}
}

// Bytes is the decoded pixel memory the cache holds.
func (c *ImageCache) Bytes() int64 { return c.bytes }

// Get returns the full-size image at path.
func (c *ImageCache) Get(path string) image.Image { return c.get(path, 0) }

// Thumb returns the image scaled so its longer side is at most side px.
func (c *ImageCache) Thumb(path string, side int) image.Image { return c.get(path, side) }

// Err returns the decode error for a path, if any.
func (c *ImageCache) Err(path string) error {
	if e := c.entries[key(path, 0)]; e != nil {
		return e.err
	}
	return nil
}

func key(path string, side int) string { return fmt.Sprintf("%d|%s", side, path) }

func stamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
}

func (c *ImageCache) get(path string, side int) image.Image {
	if path == "" {
		return nil
	}
	k := key(path, side)
	e := c.entries[k]
	c.tick++
	if e != nil {
		e.used = c.tick
	}
	if e != nil && (e.loading || e.err != nil) {
		return e.img
	}
	s := stamp(path)
	if e != nil && e.stamp == s {
		return e.img
	}
	if e == nil {
		e = &cached{used: c.tick}
		c.entries[k] = e
	}
	e.loading, e.stamp = true, s
	go func() {
		img, err := decode(path, side)
		c.post(func() {
			e.loading = false
			e.err = err
			if err == nil {
				c.bytes -= e.size
				e.img, e.size = img, pixelBytes(img)
				c.bytes += e.size
			}
			c.evict(e)
		})
	}()
	return e.img
}

func pixelBytes(img image.Image) int64 {
	b := img.Bounds()
	return int64(b.Dx()) * int64(b.Dy()) * 4
}

// evict drops the least recently used images while over the limits,
// keeping keep (the image that just arrived).
func (c *ImageCache) evict(keep *cached) {
	for len(c.entries) > c.limit || c.bytes > c.budget {
		var oldK string
		var old *cached
		for k, e := range c.entries {
			if e == keep || e.loading {
				continue
			}
			if old == nil || e.used < old.used {
				oldK, old = k, e
			}
		}
		if old == nil {
			return
		}
		c.bytes -= old.size
		delete(c.entries, oldK)
	}
}

func decode(path string, side int) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if side <= 0 || (b.Dx() <= side && b.Dy() <= side) {
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
		return rgba, nil
	}
	w, h := side, b.Dy()*side/b.Dx()
	if b.Dy() > b.Dx() {
		w, h = b.Dx()*side/b.Dy(), side
	}
	out := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	xdraw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, xdraw.Src, nil)
	return out, nil
}

// DisplaySide is the longest side images are shown at on the stage and in
// details: enough for a large window, without keeping 16 MP outputs as
// full-size textures.
const DisplaySide = 2048
