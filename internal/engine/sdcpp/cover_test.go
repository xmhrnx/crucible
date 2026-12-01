package sdcpp

import (
	"image"
	"testing"
)

func TestCoverCrop(t *testing.T) {
	cases := []struct {
		src  image.Rectangle
		w, h int
		want image.Rectangle
	}{
		{image.Rect(0, 0, 1600, 900), 1024, 1024, image.Rect(350, 0, 1250, 900)},
		{image.Rect(0, 0, 900, 1600), 1024, 1024, image.Rect(0, 350, 900, 1250)},
		{image.Rect(0, 0, 1024, 1024), 1024, 1024, image.Rect(0, 0, 1024, 1024)},
		{image.Rect(0, 0, 1000, 1000), 1600, 900, image.Rect(0, 219, 1000, 781)},
	}
	for _, c := range cases {
		if got := coverCrop(c.src, c.w, c.h); got != c.want {
			t.Errorf("%v → %dx%d: %v, want %v", c.src, c.w, c.h, got, c.want)
		}
	}
}
