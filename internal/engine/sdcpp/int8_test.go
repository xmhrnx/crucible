package sdcpp

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writeSafetensors(t *testing.T, name, header string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	b := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	if err := os.WriteFile(p, append(append(b, header...), make([]byte, 16)...), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInt8Weights(t *testing.T) {
	i8 := writeSafetensors(t, "te.safetensors", `{"__metadata__":{"format":"pt"},"a.weight":{"dtype":"I8","shape":[4,4],"data_offsets":[0,16]},"a.weight_scale":{"dtype":"F32","shape":[1],"data_offsets":[0,4]}}`)
	bf := writeSafetensors(t, "vae.safetensors", `{"a.weight":{"dtype":"BF16","shape":[4,2],"data_offsets":[0,16]}}`)
	if ok, err := int8Weights(i8); !ok || err != nil {
		t.Fatalf("int8 file: %v %v", ok, err)
	}
	if ok, err := int8Weights(bf); ok || err != nil {
		t.Fatalf("bf16 file: %v %v", ok, err)
	}
	if p, ok := int8TextEncoder(map[string][]string{"vae": {i8}, "llm": {bf}}); ok {
		t.Fatalf("a VAE isn't a text encoder: %s", p)
	}
	if _, ok := int8TextEncoder(map[string][]string{"llm": {i8}}); !ok {
		t.Fatal("int8 llm not found")
	}
}
