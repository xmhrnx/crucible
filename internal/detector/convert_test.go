package detector

import (
	"math"
	"testing"

	"github.com/nlpodyssey/gopickle/pytorch"
	"github.com/nlpodyssey/gopickle/types"
)

func TestF16(t *testing.T) {
	for _, c := range []struct {
		in   float32
		want uint16
	}{{0, 0}, {1, 0x3c00}, {-2, 0xc000}, {0.5, 0x3800}, {65504, 0x7bff}, {1e6, 0x7c00}, {6e-8, 0x0001}, {float32(math.Inf(-1)), 0xfc00}} {
		if got := f16(c.in); got != c.want {
			t.Errorf("f16(%g) = %#04x, want %#04x", c.in, got, c.want)
		}
	}
}

func tensorOf(v []float32, shape ...int) *pytorch.Tensor {
	stride := make([]int, len(shape))
	s := 1
	for i := len(shape) - 1; i >= 0; i-- {
		stride[i] = s
		s *= shape[i]
	}
	return &pytorch.Tensor{Source: &pytorch.FloatStorage{Data: v}, Size: shape, Stride: stride}
}

func module(name string, params map[string]*pytorch.Tensor, attrs map[string]any) *object {
	o := &object{Class: &stubClass{Name: name}, State: map[string]any{}}
	d := types.NewOrderedDict()
	for k, v := range params {
		d.Set(k, v)
	}
	o.State["_parameters"] = d
	for k, v := range attrs {
		o.State[k] = v
	}
	return o
}

func TestFuse(t *testing.T) {
	conv := module("Conv2d", map[string]*pytorch.Tensor{"weight": tensorOf([]float32{1, 2, 3, 4}, 2, 2, 1, 1)}, nil)
	bn := module("BatchNorm2d", map[string]*pytorch.Tensor{
		"weight": tensorOf([]float32{2, 1}, 2), "bias": tensorOf([]float32{0.5, -1}, 2),
		"running_mean": tensorOf([]float32{1, 0}, 2), "running_var": tensorOf([]float32{3, 0.999}, 2),
	}, map[string]any{"eps": 1.0})
	got, err := fuse(conv, bn, "model.0")
	if err != nil {
		t.Fatal(err)
	}
	// channel 0: scale 2/√4 = 1 → w 1, 2; b 0.5 − 1·1 = −0.5
	// channel 1: scale 1/√1.999 → w 3s, 4s; b −1
	s := float32(1 / math.Sqrt(1.999))
	want := []float32{1, 2, 3 * s, 4 * s}
	for i, w := range want {
		if math.Abs(float64(got[0].data[i]-w)) > 1e-6 {
			t.Fatalf("weight %d = %g, want %g", i, got[0].data[i], w)
		}
	}
	if got[1].data[0] != -0.5 || got[1].data[1] != -1 || !got[0].half || got[1].half {
		t.Fatalf("bias %v half %v/%v", got[1].data, got[0].half, got[1].half)
	}
}
