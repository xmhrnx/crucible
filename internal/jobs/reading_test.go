package jobs

import "testing"

func TestParseReading(t *testing.T) {
	r := parseReading("loading 686/1131 tensors from /models/sd15-q4_0.gguf --- model_loader.cpp:1188", nil)
	if r == nil || r.Tensors != 686 || r.Total != 1131 || r.File != "sd15-q4_0.gguf" {
		t.Fatalf("got %+v", r)
	}
	if parseReading("computing condition graph", r) != r {
		t.Fatal("unrelated line dropped the reading")
	}
	if parseReading("loading tensors completed, taking 3.63s", r) != nil {
		t.Fatal("completion kept the reading")
	}
}

func TestSegmentsRe(t *testing.T) {
	for _, s := range []string{"qwen_image using 3 segments", "compute buffer size: 650.00 MB(VRAM) on MTL0 (peak across 3 segments)"} {
		if m := segmentsRe.FindStringSubmatch(s); m == nil || m[1] != "3" {
			t.Errorf("%q: %v", s, m)
		}
	}
	if segmentsRe.MatchString("(peak across 1 segment)") {
		t.Error("matched a single segment")
	}
}
