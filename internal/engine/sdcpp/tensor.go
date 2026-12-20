package sdcpp

/*
#include "stable-diffusion.h"
*/
import "C"

import (
	"fmt"
	"image"
	_ "image/jpeg" // decode JPEG inputs
	_ "image/png"  // decode PNG inputs
	"os"
	"unsafe"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decode WebP inputs
)

// imageTensor loads an image file as a U8 [C,W,H] tensor with channels
// RGB (or one gray channel for masks), shrunk so its short side is at most
// maxShort when that is above 0. The caller frees it.
func imageTensor(path string, gray bool, maxShort int, fit image.Point) (*C.sd_tensor_t, error) {
	px, w, h, ch, err := imagePixels(path, gray, maxShort, fit)
	if err != nil {
		return nil, err
	}
	shape := [3]C.int64_t{C.int64_t(ch), C.int64_t(w), C.int64_t(h)}
	t := C.sd_tensor_create(C.SD_TENSOR_U8, 3, &shape[0], unsafe.Pointer(&px[0]), C.size_t(len(px)))
	if t == nil {
		return nil, fmt.Errorf("%s: %s", path, lastError())
	}
	return t, nil
}

func imagePixels(path string, gray bool, maxShort int, fit image.Point) ([]byte, int, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("%s: %w", path, err)
	}
	b := src.Bounds()
	w, h := shrunk(b.Dx(), b.Dy(), maxShort)
	if fit.X > 0 && fit.Y > 0 {
		// Cover the output size: crop the middle to its aspect, then scale,
		// so a source of another shape isn't stretched.
		b = coverCrop(b, fit.X, fit.Y)
		w, h = fit.X, fit.Y
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(rgba, rgba.Bounds(), src, b, draw.Src, nil)
	}
	ch := 3
	if gray {
		ch = 1
	}
	px := make([]byte, w*h*ch)
	for i := range w * h {
		s := rgba.Pix[i*4:]
		if gray {
			px[i] = byte((299*int(s[0]) + 587*int(s[1]) + 114*int(s[2])) / 1000)
			continue
		}
		copy(px[i*3:i*3+3], s[:3])
	}
	return px, w, h, ch, nil
}

// tensorToRGBA copies a U8 [C,W,H] image tensor into an RGBA image.
func tensorToRGBA(t *C.sd_tensor_t) *image.RGBA {
	if C.sd_tensor_type(t) != C.SD_TENSOR_U8 || C.sd_tensor_rank(t) < 3 {
		return nil
	}
	ch := int(C.sd_tensor_dim(t, 0))
	w := int(C.sd_tensor_dim(t, 1))
	h := int(C.sd_tensor_dim(t, 2))
	n := int(C.sd_tensor_byte_size(t))
	if ch < 1 || w < 1 || h < 1 || n < ch*w*h {
		return nil
	}
	src := unsafe.Slice((*byte)(C.sd_tensor_data(t)), n)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		d := img.Pix[i*4 : i*4+4]
		s := src[i*ch:]
		switch {
		case ch >= 3:
			d[0], d[1], d[2] = s[0], s[1], s[2]
		default:
			d[0], d[1], d[2] = s[0], s[0], s[0]
		}
		d[3] = 255
		if ch == 4 {
			d[3] = s[3]
		}
	}
	return img
}

// shrunk scales w×h down, keeping its aspect, so the short side is at most
// maxShort.
func shrunk(w, h, maxShort int) (int, int) {
	short := min(w, h)
	if maxShort <= 0 || short <= maxShort {
		return w, h
	}
	return max(1, w*maxShort/short), max(1, h*maxShort/short)
}

// coverCrop is the centered part of b with the aspect of w×h.
func coverCrop(b image.Rectangle, w, h int) image.Rectangle {
	bw, bh := b.Dx(), b.Dy()
	if bw*h > bh*w { // wider than the target: trim the sides
		cw := bh * w / h
		x := b.Min.X + (bw-cw)/2
		return image.Rect(x, b.Min.Y, x+cw, b.Max.Y)
	}
	ch := bw * h / w
	y := b.Min.Y + (bh-ch)/2
	return image.Rect(b.Min.X, y, b.Max.X, y+ch)
}
