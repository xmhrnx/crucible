package run

import (
	"image"
	"image/color"

	"crucible/internal/ui/maskpaint"
)

// maskOverlay keeps a small tinted rendering of a mask for drawing over
// the image, re-rasterized only when the mask changes.
type maskOverlay struct {
	sig string
	img *image.NRGBA
}

const overlaySide = 384

// image returns the overlay for m at the image's aspect, rebuilding it
// when sig (a summary of the mask) changed.
func (o *maskOverlay) image(m *maskpaint.Mask, sig string, aspect float32) *image.NRGBA {
	if sig == o.sig && o.img != nil {
		return o.img
	}
	o.sig = sig
	w := overlaySide
	h := max(int(float32(w)/aspect), 1)
	gray := m.Rasterize(w, h)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	tint := color.NRGBA{R: 255, G: 86, B: 34}
	for i, v := range gray.Pix {
		tint.A = uint8(int(v) * 150 / 255) //nolint:gosec // G115: at most 150
		out.SetNRGBA(i%w, i/w, tint)
	}
	o.img = out
	return out
}
