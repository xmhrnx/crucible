package webui

import (
	"bytes"
	"container/list"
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
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.byID[id]; !ok && len(t.byID) >= maxFileIDs {
		clear(t.byID)
	}
	t.byID[id] = path
	return id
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

// maxUpload is the largest image a browser may upload.
const maxUpload = 64 << 20

// uploadStore keeps images uploaded from browsers for the session.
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

// save stores an uploaded image under a random name, keeping its format.
func (u *uploadStore) save(r io.Reader) (id, path string, size image.Point, err error) {
	data, err := io.ReadAll(io.LimitReader(r, maxUpload+1))
	if err != nil {
		return "", "", size, err
	}
	if len(data) > maxUpload {
		return "", "", size, fmt.Errorf("images up to %d MB only", maxUpload>>20)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", "", size, errNotImage
	}
	ext := map[string]string{"png": ".png", "jpeg": ".jpg", "webp": ".webp"}[format]
	if ext == "" {
		return "", "", size, errNotImage
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", "", size, err
	}
	id = hex.EncodeToString(b)
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return "", "", size, err
	}
	path = filepath.Join(u.dir, id+ext)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", "", size, err
	}
	u.mu.Lock()
	u.byID[id] = path
	u.mu.Unlock()
	return id, path, image.Pt(cfg.Width, cfg.Height), nil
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
func (c *thumbCache) make(path string, width int) ([]byte, error) {
	c.sem <- struct{}{}
	defer func() { <-c.sem }()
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
	return buf.Bytes(), nil
}
