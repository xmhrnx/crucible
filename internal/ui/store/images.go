package store

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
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
	entries map[string]*cached // UI goroutine only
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

type cached struct {
	img     image.Image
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
}

// imageBudget is the decoded pixels the UI keeps: a few dozen full-screen
// images or several hundred thumbnails.
const imageBudget = 512 << 20

const (
	// recheck is how often a shown file is checked for changes.
	recheck = 2 * time.Second
	// staleAfter drops a queued decode nothing has asked for this long.
	staleAfter = 2 * time.Second
)

// NewImageCache keeps at most limit decoded images.
func NewImageCache(post func(func()), limit int) *ImageCache {
	return &ImageCache{post: post, entries: map[string]*cached{}, limit: limit, budget: imageBudget,
		pending: map[string]*decodeRequest{}, workers: min(max(runtime.NumCPU()/2, 1), 4)}
}

// SetDiskCache keeps downscaled copies in dir.
func (c *ImageCache) SetDiskCache(dir string) {
	c.disk = dir
	go pruneDiskCache(dir, 60*24*time.Hour)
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
		if e.loading {
			c.stillWanted(path)
			return e.img
		}
		if e.err != nil || time.Since(e.checked) < recheck {
			return e.img
		}
	}
	s := stamp(path)
	now := time.Now()
	if e != nil && e.stamp == s {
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
	if r == nil || r.stamp != s {
		r = &decodeRequest{path: path, stamp: s, sides: map[int]bool{}}
		c.pending[path] = r
	} else {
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
		delete(c.pending, r.path)
		stale := time.Since(r.wanted) > staleAfter
		c.mu.Unlock()

		sides := make([]int, 0, len(r.sides))
		for s := range r.sides {
			sides = append(sides, s)
		}
		var imgs map[int]image.Image
		var err error
		if !stale {
			imgs, err = c.load(r.path, r.stamp, sides)
		}
		c.post(func() { c.done(r.path, sides, imgs, err, stale) })
	}
}

// done stores a decode's results on the UI goroutine. A stale request
// stores nothing: the next Get asks again.
func (c *ImageCache) done(path string, sides []int, imgs map[int]image.Image, err error, stale bool) {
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
			e.img, e.size = img, pixelBytes(img)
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

// load returns path at each side: from the disk cache where it can, else
// from one decode of the file.
func (c *ImageCache) load(path, stamp string, sides []int) (map[int]image.Image, error) {
	out := map[int]image.Image{}
	var missing []int
	for _, side := range sides {
		if img := c.readDisk(path, stamp, side); img != nil {
			out[side] = img
		} else {
			missing = append(missing, side)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	src, err := decodeFile(path)
	if err != nil {
		return nil, err
	}
	for _, side := range missing {
		img, scaled := scaleTo(src, side)
		out[side] = img
		if scaled {
			c.writeDisk(path, stamp, side, img)
		}
	}
	return out, nil
}

func decodeFile(path string) (image.Image, error) {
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

// diskName is where a downscaled copy is kept: named by the file, its
// size and time, and the side, so an edited file gets a new copy.
func (c *ImageCache) diskName(path, stamp string, side int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", path, stamp, side)))
	return filepath.Join(c.disk, hex.EncodeToString(sum[:12]))
}

func (c *ImageCache) readDisk(path, stamp string, side int) image.Image {
	if c.disk == "" || side <= 0 || stamp == "" {
		return nil
	}
	for _, ext := range []string{".jpg", ".png"} {
		f, err := os.Open(c.diskName(path, stamp, side) + ext)
		if err != nil {
			continue
		}
		img, _, err := image.Decode(bufio.NewReader(f))
		f.Close()
		if err != nil {
			return nil
		}
		rgba, _ := scaleTo(img, 0)
		return rgba
	}
	return nil
}

// writeDisk keeps a downscaled copy: JPEG when it's opaque (small and
// quick to read), PNG to keep transparency.
func (c *ImageCache) writeDisk(path, stamp string, side int, img *image.RGBA) {
	if c.disk == "" || stamp == "" {
		return
	}
	if err := os.MkdirAll(c.disk, 0o755); err != nil {
		return
	}
	name := c.diskName(path, stamp, side)
	ext := ".png"
	if img.Opaque() {
		ext = ".jpg"
	}
	tmp, err := os.CreateTemp(c.disk, "tmp-*")
	if err != nil {
		return
	}
	w := bufio.NewWriter(tmp)
	if ext == ".jpg" {
		err = jpeg.Encode(w, img, &jpeg.Options{Quality: 90})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, img)
	}
	if err == nil {
		err = w.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return
	}
	// A thumbnail that fails to land is regenerated next time.
	_ = os.Rename(tmp.Name(), name+ext)
}

// pruneDiskCache deletes copies not written or read for maxAge.
func pruneDiskCache(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && time.Since(info.ModTime()) > maxAge {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// DisplaySide is the longest side images are shown at on the stage and in
// details: enough for a large window, without keeping 16 MP outputs as
// full-size textures.
const DisplaySide = 2048
