package sdcpp

import "testing"

func TestShrunk(t *testing.T) {
	for _, c := range []struct{ w, h, max, ww, wh int }{
		{4032, 3024, 1024, 1365, 1024},
		{3024, 4032, 1024, 1024, 1365},
		{800, 600, 1024, 800, 600},
		{4032, 3024, 0, 4032, 3024},
	} {
		if w, h := shrunk(c.w, c.h, c.max); w != c.ww || h != c.wh {
			t.Errorf("shrunk(%d, %d, %d) = %d×%d, want %d×%d", c.w, c.h, c.max, w, h, c.ww, c.wh)
		}
	}
}
