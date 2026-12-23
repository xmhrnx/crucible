package store

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"time"
)

// diskName is where a downscaled copy is kept: named by the file, its
// size and time, and the side, so an edited file gets a new copy.
func (c *ImageCache) diskName(path, stamp string, side int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", path, stamp, side)))
	return filepath.Join(c.disk, hex.EncodeToString(sum[:12]))
}

func (c *ImageCache) readDisk(path, stamp string, side int) *Frame {
	if c.disk == "" || side <= 0 || stamp == "" {
		return nil
	}
	name := c.diskName(path, stamp, side)
	for _, ext := range []string{".jpg", ".png"} {
		f, err := os.Open(name + ext)
		if err != nil {
			continue
		}
		img, _, err := image.Decode(bufio.NewReader(f))
		f.Close()
		if err != nil {
			return nil
		}
		rgba, _ := scaleTo(img, 0)
		return newFrame(rgba)
	}
	return nil
}

// writeDisk keeps a downscaled copy: JPEG when it's opaque (small and
// quick to read), PNG to keep transparency.
func (c *ImageCache) writeDisk(path, stamp string, side int, img *Frame) {
	if c.disk == "" || stamp == "" {
		return
	}
	if err := os.MkdirAll(c.disk, 0o755); err != nil {
		return
	}
	name := c.diskName(path, stamp, side)
	ext := ".png"
	if !img.Transparent {
		ext = ".jpg"
	}
	tmp, err := os.CreateTemp(c.disk, "tmp-*")
	if err != nil {
		return
	}
	w := bufio.NewWriter(tmp)
	if ext == ".jpg" {
		err = jpeg.Encode(w, img.RGBA, &jpeg.Options{Quality: 90})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, img.RGBA)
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
	if err := os.Rename(tmp.Name(), name+ext); err != nil {
		_ = os.Remove(tmp.Name())
	}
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
