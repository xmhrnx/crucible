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
type ImageCache struct {
	post    func(func())
	entries map[string]*cached
	order   []string
	limit   int
}

type cached struct {
	img     image.Image
	err     error
	loading bool
	stamp   string
}

// NewImageCache keeps at most limit decoded images.
func NewImageCache(post func(func()), limit int) *ImageCache {
	return &ImageCache{post: post, entries: map[string]*cached{}, limit: limit}
}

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
	if e != nil && (e.loading || e.err != nil) {
		return e.img
	}
	s := stamp(path)
	if e != nil && e.stamp == s {
		return e.img
	}
	if e == nil {
		e = &cached{}
		c.entries[k] = e
		c.order = append(c.order, k)
		c.evict()
	}
	e.loading, e.stamp = true, s
	go func() {
		img, err := decode(path, side)
		c.post(func() {
			e.loading = false
			e.err = err
			if err == nil {
				e.img = img
			}
		})
	}()
	return e.img
}

func (c *ImageCache) evict() {
	for len(c.order) > c.limit {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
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
