package manifest

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// headerOnly writes a safetensors file with the given tensor names.
func headerOnly(t *testing.T, names ...string) string {
	t.Helper()
	var parts []string
	for i, n := range names {
		parts = append(parts, `"`+n+`":{"dtype":"U8","shape":[1],"data_offsets":[`+strconv.Itoa(i)+`,`+strconv.Itoa(i+1)+`]}`)
	}
	header := "{" + strings.Join(parts, ",") + "}"
	b := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	b = append(append(b, header...), make([]byte, 2048)...)
	p := filepath.Join(t.TempDir(), "te.safetensors")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestQwen35InLLMSlot(t *testing.T) {
	pe := headerOnly(t, "model.language_model.layers.0.linear_attn.in_proj_qkv.weight", "model.language_model.embed_tokens.weight")
	vl := headerOnly(t, "model.layers.0.self_attn.q_proj.weight", "model.embed_tokens.weight")
	m := &Manifest{Architecture: "minimax-h3-image", Components: Components{TextEncoders: []TextEncoder{{Role: "llm", Path: File(pe)}}}}
	llm := func() Slot {
		for _, s := range Slots(m) {
			if s.Role == "llm" {
				return s
			}
		}
		t.Fatal("no llm slot")
		return Slot{}
	}
	var is Issues
	checkLLMFamily(&is, m, llm(), pe)
	if len(is) != 1 || is[0].Severity != Error || !strings.Contains(is[0].Message, "qwen3vl_32b_minimax_h3") {
		t.Fatalf("qwen 3.5 on sdcpp: %v", is)
	}
	m.Backend = "torch"
	is = nil
	checkLLMFamily(&is, m, llm(), pe)
	if len(is) != 1 || is[0].Severity != Warning {
		t.Fatalf("qwen 3.5 on torch: %v", is)
	}
	is = nil
	checkLLMFamily(&is, m, llm(), vl)
	if len(is) != 0 {
		t.Fatalf("qwen3-vl: %v", is)
	}
}
