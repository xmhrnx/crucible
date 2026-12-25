package webui

import (
	"bytes"
	"container/list"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // decode outputs and uploads
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode uploads

	"crucible/internal/jobs"
)

// maxFileIDs bounds the id table; previews add an id per step. Past it the
// table starts over and pages fetch fresh ids with the next state.
const maxFileIDs = 50000

// fileTable gives files opaque ids. Only files given an id are served,
// so a browser can't name any other file on this computer.
type fileTable struct {
	mu   sync.Mutex
	key  []byte
	byID map[string]string
}

func newFileTable() *fileTable {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails (crypto/rand panics instead)
	return &fileTable{key: key, byID: map[string]string{}}
}

// id is the file's id: an HMAC of its path, so it is stable for the
// session and unguessable.
func (t *fileTable) id(path string) string {
	m := hmac.New(sha256.New, t.key)
	m.Write([]byte(path))
	id := base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
	// A browser can choose the right player without fetching the media.
	if isVideo(path) {
		id += ".mp4"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.byID[id]; !ok && len(t.byID) >= maxFileIDs {
		clear(t.byID)
	}
	t.byID[id] = path
	return id
}

func isVideo(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".mp4")
}

// URL makes a file servable and returns its address.
func (t *fileTable) URL(path string) string {
	if path == "" {
		return ""
	}
	return "/files/" + t.id(path)
}

func (t *fileTable) path(id string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.byID[id]
	return p, ok
}

// idOf extracts the id from a URL made by URL.
func idOf(url string) string { return strings.TrimPrefix(url, "/files/") }

// maxUpload is the largest file a browser may upload.
const maxUpload = 64 << 20

// maxPixels is the largest image a browser may upload.
const maxPixels = 200_000_000

// uploadStore keeps files uploaded from browsers for the session.
type uploadStore struct {
	dir  string
	mu   sync.Mutex
	byID map[string]string
}

func newUploadStore(dir string) *uploadStore {
	return &uploadStore{dir: dir, byID: map[string]string{}}
}

// errNotImage rejects uploads that don't decode as an image.
var errNotImage = errors.New("not a PNG, JPEG or WebP image")

// save stores an uploaded file under a random name, keeping its format.
func (u *uploadStore) save(r io.ReadSeeker, length int64, name, kind string) (id, path string, size image.Point, err error) {
	if length > maxUpload {
		return "", "", size, fmt.Errorf("files up to %d MB only", maxUpload>>20)
	}
	if kind == "video" || kind == "audio" {
		ext := strings.ToLower(filepath.Ext(name))
		if !jobs.AcceptsMedia(kind, name) || !mediaHeader(r, ext) {
			return "", "", size, fmt.Errorf("unsupported %s file", kind)
		}
		return u.store(r, length, ext, size)
	}
	cfg, format, err := image.DecodeConfig(r)
	if err != nil {
		return "", "", size, errNotImage
	}
	ext := map[string]string{"png": ".png", "jpeg": ".jpg", "webp": ".webp"}[format]
	if ext == "" {
		return "", "", size, errNotImage
	}
	// A small file can declare a huge image; decoding it would exhaust memory.
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return "", "", size, fmt.Errorf("images up to %d megapixels only", maxPixels/1_000_000)
	}
	return u.store(r, length, ext, image.Pt(cfg.Width, cfg.Height))
}

// Check container signatures before saving browser uploads. The worker
// checks the actual streams and dimensions while decoding with FFmpeg.
func mediaHeader(r io.Reader, ext string) bool {
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return false
	}
	switch ext {
	case ".mp4", ".m4a", ".mov":
		return string(h[4:8]) == "ftyp" || (ext == ".mov" && (string(h[4:8]) == "wide" || string(h[4:8]) == "moov" || string(h[4:8]) == "mdat"))
	case ".mkv", ".webm":
		return string(h[:4]) == "\x1a\x45\xdf\xa3"
	case ".wav", ".avi", ".webp":
		return string(h[:4]) == "RIFF" && string(h[8:12]) == map[string]string{".avi": "AVI ", ".wav": "WAVE", ".webp": "WEBP"}[ext]
	case ".mp3", ".aac":
		return string(h[:3]) == "ID3" || (h[0] == 0xff && h[1]&0xe0 == 0xe0)
	case ".ogg", ".opus":
		return string(h[:4]) == "OggS"
	case ".flac":
		return string(h[:4]) == "fLaC"
	case ".gif":
		return string(h[:6]) == "GIF89a" || string(h[:6]) == "GIF87a"
	}
	return false
}

func (u *uploadStore) store(r io.ReadSeeker, length int64, ext string, size image.Point) (id, path string, _ image.Point, err error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", "", size, err
	}
	id = hex.EncodeToString(b)
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return "", "", size, err
	}
	path = filepath.Join(u.dir, id+ext)
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return "", "", size, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", "", size, err
	}
	_, copyErr := io.CopyN(file, r, length)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		_ = os.Remove(path)
		return "", "", size, err
	}
	u.mu.Lock()
	u.byID[id] = path
	u.mu.Unlock()
	return id, path, size, nil
}

// register makes an existing file usable as an upload.
func (u *uploadStore) register(path string) (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	u.mu.Lock()
	u.byID[id] = path
	u.mu.Unlock()
	return id, nil
}

// path is an upload's file.
func (u *uploadStore) path(id string) (string, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	p, ok := u.byID[id]
	return p, ok
}

// thumbCache keeps recently made thumbnails, least recently used out
// first, within a count and a byte budget.
type thumbCache struct {
	mu       sync.Mutex
	order    *list.List // of *thumb, most recent first
	byKey    map[string]*list.Element
	max      int
	maxBytes int
	bytes    int
	// sem bounds how many thumbnails are made at once, so a gallery
	// opening on a phone doesn't take the computer's CPU from the engine.
	sem chan struct{}
}

type thumb struct {
	key  string
	data []byte
}

func newThumbCache(maxItems, maxBytes int) *thumbCache {
	return &thumbCache{order: list.New(), byKey: map[string]*list.Element{}, max: maxItems, maxBytes: maxBytes, sem: make(chan struct{}, 2)}
}

func (c *thumbCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.byKey[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	th, _ := el.Value.(*thumb)
	return th.data, true
}

func (c *thumbCache) put(key string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.byKey[key]; ok {
		return
	}
	c.byKey[key] = c.order.PushFront(&thumb{key, data})
	c.bytes += len(data)
	for c.order.Len() > c.max || c.bytes > c.maxBytes {
		last := c.order.Back()
		th, _ := last.Value.(*thumb)
		c.order.Remove(last)
		delete(c.byKey, th.key)
		c.bytes -= len(th.data)
	}
}

// make returns a JPEG of the image at path, at most width pixels wide.
func (c *thumbCache) make(ctx context.Context, key, path string, width int) ([]byte, error) {
	if data, ok := c.get(key); ok {
		return data, nil
	}
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Another browser may have populated the cache while we waited.
	if data, ok := c.get(key); ok {
		return data, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > width {
		w, h = width, max(1, h*width/w)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Transparent areas show on the page's dark stage color.
	draw.Draw(dst, dst.Bounds(), image.NewUniform(stageColor), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	c.put(key, buf.Bytes())
	return buf.Bytes(), nil
}
