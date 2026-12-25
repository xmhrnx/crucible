package store

import (
	"bufio"
	"fmt"
	"image"
	"image/draw"
	"maps"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode WebP
)

// ImageCache decodes images off the UI goroutine and keeps them for the
// view. Get returns nil until the image is ready, then the view is redrawn.
// It holds at most limit images and budget bytes of pixels, dropping the
// least recently shown first.
//
// Decoding a camera photo takes a large share of a second, so:
//   - a few workers decode, newest request first (what just came into
//     view), and drop requests nothing has asked for in a while (rows
//     scrolled past);
//   - a file is decoded once for every size asked of it;
//   - downscaled copies are kept on disk (SetDiskCache), so a thumbnail
//     is decoded from the photo once, ever;
//   - files are checked for changes at most every few seconds, not on
//     every frame.
type ImageCache struct {
	post    func(func())
	entries map[imageKey]*cached // UI goroutine only
	limit   int
	budget  int64
	bytes   int64
	tick    uint64
	disk    string

	mu      sync.Mutex
	queue   []*decodeRequest // newest last
	pending map[string]*decodeRequest
	running int
	workers int
}

// Frame holds immutable display pixels. Check transparency once on the
// decoder goroutine so opaque images need only one draw call per frame.
type Frame struct {
	*image.RGBA
	Transparent bool
}

func newFrame(img *image.RGBA) *Frame {
	return &Frame{RGBA: img, Transparent: !img.Opaque()}
}

type cached struct {
	img     *Frame
	err     error
	loading bool
	stamp   string
	checked time.Time
	size    int64
	used    uint64
}

// decodeRequest is a file to decode and the sizes wanted from it.
type decodeRequest struct {
	path   string
	stamp  string
	sides  map[int]bool
	wanted time.Time
	active bool
}

// Two 2048² images for comparison take 32 MiB. Leave room for recent
// thumbnails, but don't retain hundreds of MiB of past results.
const imageBudget = 64 << 20

const (
	// recheck is how often a shown file is checked for changes.
	recheck = 2 * time.Second
	// staleAfter drops a queued decode nothing has asked for this long.
	staleAfter = 2 * time.Second
)

// NewImageCache keeps at most limit decoded images.
func NewImageCache(post func(func()), limit int) *ImageCache {
	return &ImageCache{post: post, entries: map[imageKey]*cached{}, limit: limit, budget: imageBudget,
		pending: map[string]*decodeRequest{}, workers: min(max(runtime.NumCPU()/2, 1), 2)}
}

// SetDiskCache keeps downscaled copies in dir.
func (c *ImageCache) SetDiskCache(dir string) {
	c.disk = dir
	go pruneDiskCache(dir, 60*24*time.Hour)
}

// Bytes is the decoded pixel memory the cache holds.
func (c *ImageCache) Bytes() int64 { return c.bytes }

// GridSide leaves half the pixel budget for the detail preview, recents
// and other controls. Step down on wide screens so visible tiles don't
// evict each other. Leave headroom before stepping back up so a partially
// visible row appearing during scroll doesn't keep changing the size.
func (c *ImageCache) GridSide(visible, current, preferred int) int {
	for _, side := range []int{768, 512, 384, 320, 256, 192, 160} {
		if side > preferred {
			continue
		}
		cost := int64(visible) * int64(side*side*4)
		if current > 0 && side > current {
			cost *= 2
		}
		if cost <= c.budget/2 {
			return side
		}
	}
	return 160
}

// Get returns the full-size image at path.
func (c *ImageCache) Get(path string) *Frame { return c.get(path, 0) }

// Thumb returns the image scaled so its longer side is at most side px.
func (c *ImageCache) Thumb(path string, side int) *Frame { return c.get(path, side) }

// Err returns the decode error for a path, if any.
func (c *ImageCache) Err(path string) error {
	return c.ThumbErr(path, 0)
}

// ThumbErr reports an error for a requested size once loading has finished.
func (c *ImageCache) ThumbErr(path string, side int) error {
	if e := c.entries[key(path, side)]; e != nil && !e.loading {
		return e.err
	}
	return nil
}

type imageKey struct {
	path string
	side int
}

func key(path string, side int) imageKey { return imageKey{path, side} }

func stamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
}

func (c *ImageCache) get(path string, side int) *Frame {
	if path == "" {
		return nil
	}
	k := key(path, side)
	e := c.entries[k]
	c.tick++
	if e != nil {
		e.used = c.tick
		if e.loading {
			c.stillWanted(path)
			return e.img
		}
		if time.Since(e.checked) < recheck {
			return e.img
		}
	}
	s := stamp(path)
	now := time.Now()
	if e != nil && e.stamp == s && (e.img != nil || e.err != nil) {
		e.checked = now
		return e.img
	}
	if e == nil {
		e = &cached{used: c.tick}
		c.entries[k] = e
	}
	e.loading, e.stamp, e.checked = true, s, now
	c.request(path, side, s)
	return e.img
}

// request queues a decode of path for side, newest first.
func (c *ImageCache) request(path string, side int, s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.pending[path]
	switch {
	case r == nil || r.stamp != s:
		r = &decodeRequest{path: path, stamp: s, sides: map[int]bool{}}
		c.pending[path] = r
	case r.active:
		// The full source is still being decoded for another size.
		r.sides[side] = true
		return
	default:
		c.unqueue(r)
	}
	r.sides[side] = true
	r.wanted = time.Now()
	c.queue = append(c.queue, r)
	if c.running < c.workers {
		c.running++
		go c.work()
	}
}

// stillWanted keeps a queued decode from going stale while it's shown.
func (c *ImageCache) stillWanted(path string) {
	c.mu.Lock()
	if r := c.pending[path]; r != nil {
		r.wanted = time.Now()
	}
	c.mu.Unlock()
}

// CancelThumb drops a queued size that has left the viewport. A worker
// already decoding the file can finish, and other sizes remain queued.
func (c *ImageCache) CancelThumb(path string, side int) {
	k := key(path, side)
	e := c.entries[k]
	if e == nil || !e.loading {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.pending[path]
	if r == nil || !r.sides[side] {
		return
	}
	delete(r.sides, side)
	if len(r.sides) == 0 && !r.active {
		c.unqueue(r)
		delete(c.pending, path)
	}
	if e.img == nil {
		delete(c.entries, k)
	} else {
		e.loading = false
		e.stamp, e.checked = "", time.Time{}
	}
}

func (c *ImageCache) unqueue(r *decodeRequest) {
	for i, q := range c.queue {
		if q == r {
			c.queue = append(c.queue[:i], c.queue[i+1:]...)
			return
		}
	}
}

// work decodes queued files until there are none.
func (c *ImageCache) work() {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.running--
			c.mu.Unlock()
			return
		}
		r := c.queue[len(c.queue)-1]
		c.queue = c.queue[:len(c.queue)-1]
		stale := time.Since(r.wanted) > staleAfter
		sides := slices.Collect(maps.Keys(r.sides))
		// Video posters are decoded at the requested resolution, so a
		// later, larger size must get its own FFmpeg request.
		if !stale && !IsVideo(r.path) && c.pending[r.path] == r {
			r.active = true
			clear(r.sides)
		} else if c.pending[r.path] == r {
			delete(c.pending, r.path)
		}
		c.mu.Unlock()

		var imgs map[int]*Frame
		var err error
		if !stale {
			imgs, sides, err = c.load(r, sides)
		}
		c.post(func() { c.done(r.path, sides, imgs, err, stale) })
	}
}

// done stores a decode's results on the UI goroutine. A stale request
// stores nothing: the next Get asks again.
func (c *ImageCache) done(path string, sides []int, imgs map[int]*Frame, err error, stale bool) {
	for _, side := range sides {
		e := c.entries[key(path, side)]
		if e == nil {
			continue
		}
		e.loading = false
		if stale {
			e.checked = time.Time{}
			e.stamp = ""
			continue
		}
		e.err = err
		if img := imgs[side]; img != nil {
			c.bytes -= e.size
			e.img, e.size, e.err = img, pixelBytes(img), nil
			c.bytes += e.size
		}
		c.evict(e)
	}
}

func pixelBytes(img image.Image) int64 {
	b := img.Bounds()
	return int64(b.Dx()) * int64(b.Dy()) * 4
}

// evict drops the least recently used images while over the limits,
// keeping keep (the image that just arrived).
func (c *ImageCache) evict(keep *cached) {
	for len(c.entries) > c.limit || c.bytes > c.budget {
		var oldK imageKey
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

// load serves the requested sizes from disk or one decode. A thumbnail
// requested while decoding a full image can share the same source pixels.
func (c *ImageCache) load(r *decodeRequest, sides []int) (map[int]*Frame, []int, error) {
	out := map[int]*Frame{}
	var missing []int
	for _, side := range sides {
		if img := c.readDisk(r.path, r.stamp, side); img != nil {
			out[side] = img
		} else {
			missing = append(missing, side)
		}
	}
	var src image.Image
	var err error
	if len(missing) > 0 {
		src, err = decodeFile(r.path, missing)
	}
	if r.active {
		c.mu.Lock()
		if c.pending[r.path] == r {
			delete(c.pending, r.path)
		}
		for side := range r.sides {
			sides = append(sides, side)
			missing = append(missing, side)
		}
		c.mu.Unlock()
		// All initial requests hit the disk cache, but another size
		// arrived during the lookup.
		if src == nil && err == nil && len(missing) > 0 {
			src, err = decodeFile(r.path, missing)
		}
	}
	if err != nil {
		return out, sides, err
	}
	for _, side := range missing {
		img, scaled := scaleTo(src, side)
		out[side] = newFrame(img)
		if scaled || (side > 0 && IsVideo(r.path)) {
			c.writeDisk(r.path, r.stamp, side, out[side])
		}
	}
	return out, sides, nil
}

func decodeFile(path string, sides []int) (image.Image, error) {
	if IsVideo(path) {
		// Scale in FFmpeg before transferring the frame as a PNG.
		side := 0
		for _, n := range sides {
			if n <= 0 {
				side = DisplaySide
				break
			}
			side = max(side, n)
		}
		return videoPoster(path, min(side, DisplaySide))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(bufio.NewReaderSize(f, 1<<16))
	return img, err
}

// scaleTo converts img to RGBA with its longer side at most side px (0: as
// is), and reports whether it was scaled down.
func scaleTo(img image.Image, side int) (*image.RGBA, bool) {
	b := img.Bounds()
	if side <= 0 || (b.Dx() <= side && b.Dy() <= side) {
		// The PNG decoder already returns tightly packed RGBA for RGB
		// images. Don't allocate a second full-size pixel array for Gio.
		if rgba, ok := img.(*image.RGBA); ok && b.Min == (image.Point{}) &&
			rgba.Stride == 4*b.Dx() && cap(rgba.Pix) == rgba.Stride*b.Dy() {
			return rgba, false
		}
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
		return rgba, false
	}
	w, h := side, b.Dy()*side/b.Dx()
	if b.Dy() > b.Dx() {
		w, h = b.Dx()*side/b.Dy(), side
	}
	out := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	xdraw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, xdraw.Src, nil)
	return out, true
}

// DisplaySide is the longest side images are shown at on the stage and in
// details: enough for a large window, without keeping 16 MP outputs as
// full-size textures.
const DisplaySide = 2048
