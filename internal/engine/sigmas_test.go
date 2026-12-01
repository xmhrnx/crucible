package engine

import "testing"

func TestParseSigmas(t *testing.T) {
	if v, err := ParseSigmas("14.61, 7.8 3.5,0"); err != nil || len(v) != 4 || v[3] != 0 {
		t.Fatalf("list: %v %v", v, err)
	}
	if v, err := ParseSigmas("minimax-h3-image"); err != nil || len(v) != 7 {
		t.Fatalf("preset: %v %v", v, err)
	}
	if v, err := ParseSigmas(""); err != nil || v != nil {
		t.Fatalf("empty: %v %v", v, err)
	}
	for _, bad := range []string{"1, 2, 0", "1", "1, x, 0", "1, -0.5"} {
		if _, err := ParseSigmas(bad); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}
