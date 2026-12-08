package gguf

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// writeTestFile writes a GGUF with a flattened F32 patch embed of shape
// [out=3, in=2, t=2, h=2, w=2] whose element value encodes its position,
// its bias, and one ordinary tensor.
func writeTestFile(t *testing.T, path string) {
	const out, in, tt, h, w = 3, 2, 2, 2, 2
	var patch []float32
	for o := range out {
		for c := range in {
			for k := range tt {
				for y := range h {
					for x := range w {
						patch = append(patch, float32(o*10000+c*1000+k*100+y*10+x))
					}
				}
			}
		}
	}
	bias := []float32{7, 8, 9}
	other := []float32{1, 2, 3, 4}
	shape := []int64{out, in, tt, h, w}
	arr := binary.LittleEndian.AppendUint32(nil, tInt64)
	arr = binary.LittleEndian.AppendUint64(arr, uint64(len(shape)))
	for _, d := range shape {
		arr = binary.LittleEndian.AppendUint64(arr, uint64(d))
	}
	kvs := []KV{{Key: "general.architecture", Type: tString, Raw: appendString(nil, "qwen3vl")},
		{Key: ComfyShapePrefix + "visual.patch_embed.proj.weight", Type: tArray, Raw: arr}}
	type ten struct {
		name string
		dims []uint64
		data []float32
	}
	tens := []ten{
		{"visual.patch_embed.proj.weight", []uint64{in * tt * h * w, out}, patch},
		{"visual.patch_embed.proj.bias", []uint64{out}, bias},
		{"blk.0.attn_norm.weight", []uint64{4}, other},
	}
	b := []byte("GGUF")
	b = binary.LittleEndian.AppendUint32(b, 3)
	b = binary.LittleEndian.AppendUint64(b, uint64(len(tens)))
	b = binary.LittleEndian.AppendUint64(b, uint64(len(kvs)))
	for _, kv := range kvs {
		b = appendString(b, kv.Key)
		b = binary.LittleEndian.AppendUint32(b, kv.Type)
		b = append(b, kv.Raw...)
	}
	var off uint64
	var offs []uint64
	for _, tn := range tens {
		off = uint64(align(int64(off), 32))
		offs = append(offs, off)
		b = appendString(b, tn.name)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(tn.dims)))
		for _, d := range tn.dims {
			b = binary.LittleEndian.AppendUint64(b, d)
		}
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint64(b, off)
		off += uint64(len(tn.data) * 4)
	}
	b = append(b, make([]byte, align(int64(len(b)), 32)-int64(len(b)))...)
	data := make([]byte, off)
	for i, tn := range tens {
		for j, v := range tn.data {
			binary.LittleEndian.PutUint32(data[offs[i]+uint64(j*4):], mathFloat32bits(v))
		}
	}
	if err := os.WriteFile(path, append(b, data...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readF32(t *testing.T, path string, g *File, name string) []float32 {
	for _, tn := range g.Tensors {
		if tn.Name != name {
			continue
		}
		f, _ := os.ReadFile(path)
		n := product(tn.Dims)
		out := make([]float32, n)
		for i := range out {
			out[i] = mathFloat32frombits(binary.LittleEndian.Uint32(f[g.DataStart+int64(tn.Offset)+int64(i*4):]))
		}
		return out
	}
	t.Fatalf("no tensor %s", name)
	return nil
}

func TestFixSplitsComfyPatchEmbed(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "te.gguf"), filepath.Join(dir, "te.sdcpp.gguf")
	writeTestFile(t, src)
	if err := Fix(src, dst, nil); err != nil {
		t.Fatal(err)
	}
	g, err := Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.NeedsFix()) != 0 {
		t.Fatal("orig_shape key kept")
	}
	for k := range 2 {
		name := "visual.patch_embed.proj." + string(rune('0'+k)) + ".weight"
		got := readF32(t, dst, g, name)
		i := 0
		for o := range 3 {
			for c := range 2 {
				for y := range 2 {
					for x := range 2 {
						want := float32(o*10000 + c*1000 + k*100 + y*10 + x)
						if got[i] != want {
							t.Fatalf("%s[%d] = %v, want %v", name, i, got[i], want)
						}
						i++
					}
				}
			}
		}
	}
	if b := readF32(t, dst, g, "visual.patch_embed.bias"); b[2] != 9 {
		t.Fatalf("bias %v", b)
	}
	if o := readF32(t, dst, g, "blk.0.attn_norm.weight"); o[3] != 4 {
		t.Fatalf("other tensor %v", o)
	}
}

func TestParseRejectsHugeArray(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("GGUF")
	for _, v := range []any{uint32(3), uint64(0), uint64(1)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.Write(appendString(nil, "k"))
	_ = binary.Write(&b, binary.LittleEndian, tArray)
	_ = binary.Write(&b, binary.LittleEndian, tUint32)
	_ = binary.Write(&b, binary.LittleEndian, uint64(1)<<62)
	if _, err := parse(&b); err == nil {
		t.Fatal("parse accepted a 2^62-element array")
	}
}

func TestIntsRejectsShortBody(t *testing.T) {
	raw := binary.LittleEndian.AppendUint32(nil, tInt32)
	raw = binary.LittleEndian.AppendUint64(raw, 4)
	raw = binary.LittleEndian.AppendUint32(raw, 7) // one element, header claims four
	if _, ok := (KV{Type: tArray, Raw: raw}).Ints(); ok {
		t.Fatal("Ints read past the array body")
	}
}
