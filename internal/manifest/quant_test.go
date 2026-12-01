package manifest

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// comfyQuantFile writes a safetensors file with one comfy_quant entry.
func comfyQuantFile(t *testing.T, format string) string {
	t.Helper()
	conf := fmt.Sprintf(`{"format": %q}`, format)
	header := fmt.Sprintf(`{"blocks.0.qkv.weight":{"dtype":"U8","shape":[4,4],"data_offsets":[0,16]},"blocks.0.qkv.comfy_quant":{"dtype":"U8","shape":[%d],"data_offsets":[16,%d]}}`, len(conf), 16+len(conf))
	b := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	b = append(append(append(b, header...), make([]byte, 16)...), conf...)
	b = append(b, make([]byte, 2048)...)
	p := filepath.Join(t.TempDir(), "dit.safetensors")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestComfyQuant(t *testing.T) {
	nv := comfyQuantFile(t, "nvfp4")
	if f, err := ComfyQuantFormats(nv); err != nil || len(f) != 1 || f[0] != "nvfp4" {
		t.Fatalf("formats %v %v", f, err)
	}
	m := &Manifest{Architecture: "minimax-h3-image", Components: Components{DiffusionModel: &Component{Path: File(nv)}}}
	var is Issues
	checkQuant(&is, m, Slots(m)[0], nv)
	if len(is) != 1 || is[0].Fix != FixUseTorch || is[0].Severity != Error {
		t.Fatalf("sdcpp: %v", is)
	}
	m.Backend = "torch"
	is = nil
	SetEnv(Env{Accelerator: "cuda"})
	defer SetEnv(Env{})
	checkQuant(&is, m, Slots(m)[0], nv)
	if len(is) != 0 {
		t.Fatalf("torch on cuda: %v", is)
	}
	i8 := comfyQuantFile(t, "int8_tensorwise")
	is = nil
	m.Backend = ""
	checkQuant(&is, m, Slots(m)[0], i8)
	if len(is) != 0 {
		t.Fatalf("int8 on sdcpp: %v", is)
	}
}

func TestBadChoice(t *testing.T) {
	for _, c := range []struct {
		backend, bind, v string
		ok               bool
	}{
		{"", "sample_method", "er_sde", true},
		{"", "sample_method", "dpm++2m_sde_bt", true},
		{"", "scheduler", "kl_optimal", true},
		{"", "sample_method", "uni_pc", false},
		{"torch", "sample_method", "uni_pc", true},
		{"torch", "scheduler", "linear_quadratic", true},
		{"torch", "sample_method", "nope", false},
	} {
		if got := badChoice(c.backend, c.bind, c.v) == ""; got != c.ok {
			t.Errorf("%s %s %s: ok=%v", c.backend, c.bind, c.v, got)
		}
	}
}
