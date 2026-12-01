package detector

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// tensor is a converted tensor; half ones are written as F16.
type tensor struct {
	data  []float32
	shape []int
	half  bool
}

// writeSafetensors writes the tensors in name order, then renames the
// file into place so a failed write leaves nothing behind.
func writeSafetensors(path string, tensors map[string]tensor, meta map[string]string) error {
	names := make([]string, 0, len(tensors))
	for n := range tensors {
		names = append(names, n)
	}
	sort.Strings(names)
	header := map[string]any{"__metadata__": meta}
	var body bytes.Buffer
	for _, n := range names {
		t := tensors[n]
		start := body.Len()
		dtype := "F32"
		if t.half {
			dtype = "F16"
			for _, v := range t.data {
				_ = binary.Write(&body, binary.LittleEndian, f16(v))
			}
		} else {
			for _, v := range t.data {
				_ = binary.Write(&body, binary.LittleEndian, math.Float32bits(v))
			}
		}
		header[n] = map[string]any{"dtype": dtype, "shape": t.shape, "data_offsets": []int{start, body.Len()}}
	}
	h, err := json.Marshal(header)
	if err != nil {
		return err
	}
	for len(h)%8 != 0 {
		h = append(h, ' ')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_ = binary.Write(f, binary.LittleEndian, uint64(len(h)))
	_, _ = f.Write(h)
	_, err = f.Write(body.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// f16 converts to IEEE half precision, rounding to nearest even.
func f16(v float32) uint16 {
	b := math.Float32bits(v)
	sign := uint16(b>>16) & 0x8000
	exp := int((b>>23)&0xff) - 127 + 15
	mant := b & 0x7fffff
	switch {
	case (b>>23)&0xff == 0xff:
		if mant != 0 {
			return sign | 0x7e00
		}
		return sign | 0x7c00
	case exp >= 0x1f:
		return sign | 0x7c00
	case exp <= 0:
		if exp < -10 {
			return sign
		}
		mant |= 0x800000
		shift := uint32(14 - exp)
		half := mant >> shift
		rem := mant & (1<<shift - 1)
		mid := uint32(1) << (shift - 1)
		if rem > mid || (rem == mid && half&1 == 1) {
			half++
		}
		return sign | uint16(half)
	}
	half := uint32(exp)<<10 | mant>>13
	rem := mant & 0x1fff
	if rem > 0x1000 || (rem == 0x1000 && half&1 == 1) {
		half++
	}
	return sign | uint16(half)
}
