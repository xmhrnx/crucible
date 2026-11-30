// Package demo is a backend that draws procedural images instead of
// running a model. It exists so the app, the worker protocol and the UI
// can be developed and tested without model files or a GPU build of
// stable-diffusion.cpp. It is selected with --backend=demo.
package demo

import (
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"math/rand"
	"os"
	"time"

	"crucible/internal/engine"
)

// Backend is the demo backend.
type Backend struct {
	loaded *engine.LoadSpec
}

// New returns an unloaded demo backend.
func New() *Backend { return &Backend{} }

func (b *Backend) Name() string    { return "demo" }
func (b *Backend) Device() string  { return "CPU (procedural demo)" }
func (b *Backend) Version() string { return "demo" }
func (b *Backend) CanCancel() bool { return true }

// Memory reports a plausible footprint while a model is loaded.
func (b *Backend) Memory() engine.Memory {
	if b.loaded == nil {
		return engine.Memory{Used: 0, Total: 16 << 30, Known: true}
	}
	return engine.Memory{Used: 6 << 30, Total: 16 << 30, Known: true}
}

// Load pretends to read each component, reporting byte progress.
func (b *Backend) Load(ctx context.Context, spec engine.LoadSpec, cb engine.Callbacks) error {
	for role, files := range spec.Files {
		var total int64
		for _, f := range files {
			if st, err := os.Stat(f); err == nil {
				total += st.Size()
			}
		}
		if total == 0 {
			total = 1 << 30
		}
		for i := int64(1); i <= 10; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			time.Sleep(40 * time.Millisecond)
			if cb.Loading != nil {
				cb.Loading(role, total*i/10, total)
			}
		}
	}
	s := spec
	b.loaded = &s
	return nil
}

// Unload forgets the model.
func (b *Backend) Unload() error {
	b.loaded = nil
	return nil
}

// Generate draws one image per batch item, revealing it over the steps.
func (b *Backend) Generate(ctx context.Context, p engine.Params, cb engine.Callbacks) ([]*image.RGBA, engine.Timings, error) {
	if b.loaded == nil {
		return nil, engine.Timings{}, fmt.Errorf("no model loaded")
	}
	start := time.Now()
	var t engine.Timings
	w, h := clampSize(p.Width), clampSize(p.Height)
	steps := max(p.SampleSteps, 1)
	batch := max(p.BatchCount, 1)

	if cb.Progress != nil {
		cb.Progress(0, steps, engine.PhaseEncode)
	}
	time.Sleep(120 * time.Millisecond)
	t.TextEncode = time.Since(start)

	var ref image.Image
	if len(p.RefImages) > 0 {
		ref = loadImage(p.RefImages[0])
	} else if p.InitImage != "" {
		ref = loadImage(p.InitImage)
	}
	mask := loadImage(p.Mask)

	out := make([]*image.RGBA, 0, batch)
	for i := 0; i < batch; i++ {
		seed := p.Seed + int64(i)
		target := render(w, h, seed, p.Prompt, ref, mask)
		rng := rand.New(rand.NewSource(seed))
		for s := 1; s <= steps; s++ {
			stepStart := time.Now()
			if ctx.Err() != nil {
				return nil, t, engine.ErrCanceled
			}
			time.Sleep(time.Duration(25+w*h/40000) * time.Millisecond)
			if cb.Progress != nil {
				cb.Progress(s, steps, engine.PhaseSample)
			}
			if cb.Preview != nil && (s%2 == 0 || s == steps) {
				cb.Preview(noisy(target, float64(s)/float64(steps), rng))
			}
			t.Steps = append(t.Steps, time.Since(stepStart))
		}
		decode := time.Now()
		if cb.Progress != nil {
			cb.Progress(steps, steps, engine.PhaseDecode)
		}
		time.Sleep(80 * time.Millisecond)
		t.VAEDecode += time.Since(decode)
		out = append(out, target)
	}
	t.Total = time.Since(start)
	t.PeakMemory = 6 << 30
	return out, t, nil
}

func clampSize(v int) int {
	if v <= 0 {
		return 1024
	}
	return min(max(v, 64), 6400)
}

func loadImage(path string) image.Image {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return img
}

// render paints soft colored blobs chosen from the seed and the prompt; with
// a reference image it re-colors the reference instead, so edits look like
// edits.
func render(w, h int, seed int64, prompt string, ref, mask image.Image) *image.RGBA {
	hs := fnv.New64a()
	hs.Write([]byte(prompt))
	rng := rand.New(rand.NewSource(seed ^ int64(hs.Sum64())))
	hue := rng.Float64() * 360
	type blob struct{ x, y, r, hue float64 }
	blobs := make([]blob, 6)
	for i := range blobs {
		blobs[i] = blob{rng.Float64(), rng.Float64(), 0.2 + rng.Float64()*0.4, hue + rng.Float64()*120 - 60}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			r, g, b := hsv(hue+fy*40, 0.5, 0.15+0.2*fy)
			for _, bl := range blobs {
				d := math.Hypot(fx-bl.x, fy-bl.y) / bl.r
				if d < 1 {
					a := (1 - d*d) * 0.7
					br, bg, bb := hsv(bl.hue, 0.65, 0.95)
					r, g, b = lerp(r, br, a), lerp(g, bg, a), lerp(b, bb, a)
				}
			}
			if ref != nil {
				rr, rg, rb := sample(ref, fx, fy)
				amount := 0.55
				if mask != nil {
					m, _, _ := sample(mask, fx, fy)
					amount *= m
				}
				l := 0.3*rr + 0.59*rg + 0.11*rb
				r, g, b = lerp(rr, l*r*1.6, amount), lerp(rg, l*g*1.6, amount), lerp(rb, l*b*1.6, amount)
			}
			img.SetRGBA(x, y, color.RGBA{u8(r), u8(g), u8(b), 255})
		}
	}
	return img
}

func noisy(target *image.RGBA, t float64, rng *rand.Rand) *image.RGBA {
	const side = 128
	b := target.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, side, side*b.Dy()/b.Dx()))
	ob := out.Bounds()
	for y := 0; y < ob.Dy(); y++ {
		for x := 0; x < ob.Dx(); x++ {
			c := target.RGBAAt(x*b.Dx()/ob.Dx(), y*b.Dy()/ob.Dy())
			n := rng.Float64() * 255
			out.SetRGBA(x, y, color.RGBA{
				uint8(lerp(n, float64(c.R), t)), uint8(lerp(n, float64(c.G), t)), uint8(lerp(n, float64(c.B), t)), 255,
			})
		}
	}
	return out
}

func sample(img image.Image, fx, fy float64) (r, g, b float64) {
	bd := img.Bounds()
	x := bd.Min.X + int(fx*float64(bd.Dx()-1))
	y := bd.Min.Y + int(fy*float64(bd.Dy()-1))
	cr, cg, cb, _ := img.At(x, y).RGBA()
	return float64(cr) / 65535, float64(cg) / 65535, float64(cb) / 65535
}

func hsv(h, s, v float64) (r, g, b float64) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 60
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	switch int(h) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := v - c
	return r + m, g + m, b + m
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func u8(v float64) uint8 { return uint8(math.Max(0, math.Min(1, v)) * 255) }

func init() {
	engine.Register("demo", func() (engine.Backend, error) { return New(), nil })
}
