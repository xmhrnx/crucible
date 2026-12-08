package jobs

import (
	"image"
	"image/png"
	"os"

	"golang.org/x/image/draw"
)

// keepAlpha gives the PNG at out the transparency of src (the init image),
// cropped to the output's aspect from the center and scaled, as the engine
// fits the init image. It does nothing when src has no transparency.
func keepAlpha(out, src string) error {
	alpha, err := alphaOf(src)
	if err != nil || alpha == nil {
		return err
	}
	f, err := os.Open(out)
	if err != nil {
		return err
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		return err
	}
	b := img.Bounds()
	crop := coverRect(alpha.Bounds(), b.Dx(), b.Dy())
	scaled := image.NewAlpha(b)
	draw.CatmullRom.Scale(scaled, b, alpha, crop, draw.Src, nil)
	rgba := image.NewNRGBA(b)
	draw.Draw(rgba, b, img, b.Min, draw.Src)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			rgba.Pix[rgba.PixOffset(x, y)+3] = scaled.AlphaAt(x, y).A
		}
	}
	tmp := out + ".alpha"
	w, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = png.Encode(w, rgba)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, out)
}

// alphaOf returns an image's alpha channel, or nil when it is opaque.
func alphaOf(path string) (*image.Alpha, error) {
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
	a := image.NewAlpha(b)
	opaque := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, av := img.At(x, y).RGBA()
			v := uint8(av >> 8) //nolint:gosec // G115: 16-bit alpha >> 8 fits a byte
			a.Pix[a.PixOffset(x, y)] = v
			opaque = opaque && v == 255
		}
	}
	if opaque {
		return nil, nil
	}
	return a, nil
}

// coverRect is the centered part of b with the aspect of w×h.
func coverRect(b image.Rectangle, w, h int) image.Rectangle {
	bw, bh := b.Dx(), b.Dy()
	if bw*h > bh*w {
		cw := bh * w / h
		x := b.Min.X + (bw-cw)/2
		return image.Rect(x, b.Min.Y, x+cw, b.Max.Y)
	}
	ch := bw * h / w
	y := b.Min.Y + (bh-ch)/2
	return image.Rect(b.Min.X, y, b.Max.X, y+ch)
}
