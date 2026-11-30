// Package maskpaint holds an inpainting mask as brush strokes in image
// coordinates and rasterizes it to a grayscale PNG for the engine. It has no
// UI code; the mask painter component edits a Mask.
package maskpaint

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
)

// Point is a position normalized to the image: 0..1 on both axes.
type Point struct{ X, Y float32 }

// Stroke is one drag of the brush or eraser. Radius is a fraction of the
// image width.
type Stroke struct {
	Points []Point
	Radius float32
	Erase  bool
}

// Mask is the painted mask for one image input.
type Mask struct {
	Strokes  []Stroke
	Imported image.Image // a mask PNG loaded from disk, painted under the strokes
	Invert   bool
	Feather  float32 // blur radius as a fraction of the image width
}

// Empty reports whether nothing is painted or imported.
func (m *Mask) Empty() bool {
	return m == nil || (len(m.Strokes) == 0 && m.Imported == nil && !m.Invert)
}

// Clear removes strokes and the imported mask.
func (m *Mask) Clear() {
	m.Strokes, m.Imported, m.Invert = nil, nil, false
}

// Undo removes the last stroke.
func (m *Mask) Undo() {
	if n := len(m.Strokes); n > 0 {
		m.Strokes = m.Strokes[:n-1]
	}
}

// Rasterize draws the mask at w×h: white is regenerated, black kept.
func (m *Mask) Rasterize(w, h int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	if m.Imported != nil {
		draw.Draw(img, img.Bounds(), scaled(m.Imported, w, h), image.Point{}, draw.Src)
	}
	for _, s := range m.Strokes {
		v := uint8(255)
		if s.Erase {
			v = 0
		}
		r := float64(s.Radius) * float64(w)
		for i, p := range s.Points {
			stamp(img, float64(p.X)*float64(w), float64(p.Y)*float64(h), r, v)
			if i > 0 {
				q := s.Points[i-1]
				dx, dy := float64(p.X-q.X)*float64(w), float64(p.Y-q.Y)*float64(h)
				steps := int(math.Hypot(dx, dy)/math.Max(r/3, 1)) + 1
				for k := 1; k < steps; k++ {
					t := float64(k) / float64(steps)
					stamp(img, float64(q.X)*float64(w)+dx*t, float64(q.Y)*float64(h)+dy*t, r, v)
				}
			}
		}
	}
	if m.Feather > 0 {
		img = blur(img, int(float64(m.Feather)*float64(w)))
	}
	if m.Invert {
		for i := range img.Pix {
			img.Pix[i] = 255 - img.Pix[i]
		}
	}
	return img
}

// WritePNG rasterizes the mask to a file.
func (m *Mask) WritePNG(path string, w, h int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, m.Rasterize(w, h)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func stamp(img *image.Gray, cx, cy, r float64, v uint8) {
	b := img.Bounds()
	x0, x1 := max(int(cx-r), b.Min.X), min(int(cx+r)+1, b.Max.X)
	y0, y1 := max(int(cy-r), b.Min.Y), min(int(cy+r)+1, b.Max.Y)
	r2 := r * r
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			if dx*dx+dy*dy <= r2 {
				img.SetGray(x, y, color.Gray{v})
			}
		}
	}
}

func scaled(src image.Image, w, h int) image.Image {
	out := image.NewGray(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.GrayModel.Convert(src.At(sb.Min.X+x*sb.Dx()/w, sb.Min.Y+y*sb.Dy()/h)).(color.Gray)
			out.SetGray(x, y, c)
		}
	}
	return out
}

// blur is a separable box blur, run three times to approximate a Gaussian.
func blur(img *image.Gray, r int) *image.Gray {
	if r < 1 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	tmp := make([]int, w*h)
	src := img.Pix
	for pass := 0; pass < 3; pass++ {
		for y := 0; y < h; y++ {
			sum := 0
			for x := -r; x <= r; x++ {
				sum += int(src[y*w+clamp(x, w)])
			}
			for x := 0; x < w; x++ {
				tmp[y*w+x] = sum / (2*r + 1)
				sum += int(src[y*w+clamp(x+r+1, w)]) - int(src[y*w+clamp(x-r, w)])
			}
		}
		out := make([]uint8, w*h)
		for x := 0; x < w; x++ {
			sum := 0
			for y := -r; y <= r; y++ {
				sum += tmp[clamp(y, h)*w+x]
			}
			for y := 0; y < h; y++ {
				out[y*w+x] = uint8(sum / (2*r + 1))
				sum += tmp[clamp(y+r+1, h)*w+x] - tmp[clamp(y-r, h)*w+x]
			}
		}
		src = out
	}
	return &image.Gray{Pix: src, Stride: w, Rect: image.Rect(0, 0, w, h)}
}

func clamp(v, n int) int { return min(max(v, 0), n-1) }
