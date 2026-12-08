package gguf

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// ComfyShapePrefix marks a key ComfyUI-GGUF writes when it stores a
// tensor with a shape GGUF can't hold (more than 4 dimensions) flattened.
const ComfyShapePrefix = "comfy.gguf.orig_shape."

// NeedsFix reports the tensors stored with a ComfyUI-only shape.
func (g *File) NeedsFix() []string {
	var out []string
	for _, kv := range g.KVs {
		if after, ok := strings.CutPrefix(kv.Key, ComfyShapePrefix); ok {
			out = append(out, after)
		}
	}
	return out
}

// element sizes of the unquantized types a split can handle: F32, F16, BF16.
var elemSize = map[uint32]uint64{0: 4, 1: 2, 30: 2}

// plan is what a rewrite does to one source tensor: emit outputs, each a
// new tensor built from strided slices of the source.
type plan struct {
	src  Tensor
	outs []Tensor
	// slices[i] for output i: copy `run` bytes at src offsets start+k*stride
	// for k in [0, count).
	slices []slicer
}

type slicer struct{ start, stride, run, count uint64 }

func whole(t Tensor, size uint64) slicer { return slicer{0, size, size, 1} }

// Fix writes a copy of src to dst with ComfyUI-flattened tensors restored
// to shapes stable-diffusion.cpp reads. progress (may be nil) gets bytes
// written so far and the total.
func Fix(src, dst string, progress func(done, total int64)) error {
	g, err := Open(src)
	if err != nil {
		return err
	}
	shapes := map[string][]int64{}
	var kvs []KV
	for _, kv := range g.KVs {
		if name, ok := strings.CutPrefix(kv.Key, ComfyShapePrefix); ok {
			dims, ok := kv.Ints()
			if !ok || slices.ContainsFunc(dims, func(d int64) bool { return d <= 0 }) {
				return fmt.Errorf("can't read %s", kv.Key)
			}
			shapes[name] = dims
			continue
		}
		kvs = append(kvs, kv)
	}
	if len(shapes) == 0 {
		return errors.New("nothing to fix: no ComfyUI-flattened tensors")
	}
	sizes, err := tensorSizes(g, src)
	if err != nil {
		return err
	}
	var plans []plan
	renames := map[string]string{}
	for _, t := range g.Tensors {
		p := plan{src: t}
		shape, flattened := shapes[t.Name]
		switch {
		case !flattened:
			p.outs = []Tensor{t}
			p.slices = []slicer{whole(t, sizes[t.Name])}
		case len(shape) <= 4:
			nt := t
			nt.Dims = reverse(shape)
			if product(nt.Dims) != product(t.Dims) {
				return fmt.Errorf("%s: shape %v doesn't match %v", t.Name, shape, t.Dims)
			}
			p.outs = []Tensor{nt}
			p.slices = []slicer{whole(t, sizes[t.Name])}
		case len(shape) == 5 && strings.HasSuffix(t.Name, "patch_embed.proj.weight"):
			outs, slices, err := splitPatchEmbed(t, shape)
			if err != nil {
				return err
			}
			p.outs, p.slices = outs, slices
			base := strings.TrimSuffix(t.Name, "proj.weight")
			renames[base+"proj.bias"] = base + "bias"
		default:
			return fmt.Errorf("%s: can't convert a %d-D tensor of shape %v", t.Name, len(shape), shape)
		}
		plans = append(plans, p)
	}
	for i := range plans {
		for j := range plans[i].outs {
			if n, ok := renames[plans[i].outs[j].Name]; ok {
				plans[i].outs[j].Name = n
			}
		}
	}
	return write(src, dst, g, kvs, plans, progress)
}

// splitPatchEmbed turns a Conv3d weight [out, in, 2, h, w], stored
// flattened as GGUF dims [in*2*h*w, out], into two Conv2d weights
// [out, in, h, w] (one per temporal slice): the split layout
// stable-diffusion.cpp loads as patch_embed.proj.0 / .1.
func splitPatchEmbed(t Tensor, shape []int64) ([]Tensor, []slicer, error) {
	out, in, tt, h, w := uint64(shape[0]), uint64(shape[1]), uint64(shape[2]), uint64(shape[3]), uint64(shape[4])
	es, ok := elemSize[t.Type]
	if !ok {
		return nil, nil, fmt.Errorf("%s: can only split F32/F16/BF16 tensors (type %d)", t.Name, t.Type)
	}
	if tt != 2 || product(t.Dims) != out*in*tt*h*w {
		return nil, nil, fmt.Errorf("%s: unexpected shape %v for dims %v", t.Name, shape, t.Dims)
	}
	base := strings.TrimSuffix(t.Name, "proj.weight")
	var outs []Tensor
	var slices []slicer
	for k := range tt {
		outs = append(outs, Tensor{Name: fmt.Sprintf("%sproj.%d.weight", base, k), Dims: []uint64{w, h, in, out}, Type: t.Type})
		// Source rows are [in][t][h][w] per output channel; slice k takes
		// h*w elements at every (out, in), stride t*h*w.
		slices = append(slices, slicer{start: k * h * w * es, stride: tt * h * w * es, run: h * w * es, count: out * in})
	}
	return outs, slices, nil
}

func product(d []uint64) uint64 {
	p := uint64(1)
	for _, x := range d {
		p *= x
	}
	return p
}

func reverse(s []int64) []uint64 {
	out := make([]uint64, len(s))
	for i, v := range s {
		out[len(s)-1-i] = uint64(v)
	}
	return out
}

// tensorSizes derives each tensor's byte size from the next offset (GGUF
// doesn't store sizes; quantized block sizes vary by type).
func tensorSizes(g *File, path string) (map[string]uint64, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	dataEnd := uint64(st.Size() - g.DataStart)
	order := make([]Tensor, len(g.Tensors))
	copy(order, g.Tensors)
	sortByOffset(order)
	sizes := map[string]uint64{}
	for i, t := range order {
		end := dataEnd
		if i+1 < len(order) {
			end = order[i+1].Offset
		}
		size := end - t.Offset
		if es, ok := elemSize[t.Type]; ok {
			size = product(t.Dims) * es // exact, without the alignment padding
		}
		sizes[t.Name] = size
	}
	return sizes, nil
}

func sortByOffset(t []Tensor) {
	for i := 1; i < len(t); i++ {
		for j := i; j > 0 && t[j].Offset < t[j-1].Offset; j-- {
			t[j], t[j-1] = t[j-1], t[j]
		}
	}
}

func write(srcPath, dstPath string, g *File, kvs []KV, plans []plan, progress func(done, total int64)) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := dstPath + ".partial"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			out.Close()
			os.Remove(tmp)
		}
	}()
	al := g.Alignment
	// Lay out output tensors and their offsets.
	var all []Tensor
	var off uint64
	for _, p := range plans {
		for i := range p.outs {
			size := p.slices[i].run * p.slices[i].count
			off = uint64(align(int64(off), int64(al)))
			p.outs[i].Offset = off
			off += size
			all = append(all, p.outs[i])
		}
	}
	total := int64(off)
	w := bufio.NewWriterSize(out, 4<<20)
	hdr := []byte("GGUF")
	hdr = binary.LittleEndian.AppendUint32(hdr, g.Version)
	hdr = binary.LittleEndian.AppendUint64(hdr, uint64(len(all)))
	hdr = binary.LittleEndian.AppendUint64(hdr, uint64(len(kvs)))
	for _, kv := range kvs {
		hdr = appendString(hdr, kv.Key)
		hdr = binary.LittleEndian.AppendUint32(hdr, kv.Type)
		hdr = append(hdr, kv.Raw...)
	}
	for _, t := range all {
		hdr = appendString(hdr, t.Name)
		hdr = binary.LittleEndian.AppendUint32(hdr, uint32(len(t.Dims)))
		for _, d := range t.Dims {
			hdr = binary.LittleEndian.AppendUint64(hdr, d)
		}
		hdr = binary.LittleEndian.AppendUint32(hdr, t.Type)
		hdr = binary.LittleEndian.AppendUint64(hdr, t.Offset)
	}
	pad := align(int64(len(hdr)), int64(al)) - int64(len(hdr))
	hdr = append(hdr, make([]byte, pad)...)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	var written uint64
	buf := make([]byte, 0)
	for _, p := range plans {
		for i, t := range p.outs {
			if gap := t.Offset - written; gap > 0 {
				if _, err := w.Write(make([]byte, gap)); err != nil {
					return err
				}
				written += gap
			}
			s := p.slices[i]
			base := g.DataStart + int64(p.src.Offset)
			if s.count == 1 {
				if _, err := io.Copy(w, io.NewSectionReader(src, base+int64(s.start), int64(s.run))); err != nil {
					return err
				}
			} else {
				if uint64(cap(buf)) < s.run {
					buf = make([]byte, s.run)
				}
				for k := range s.count {
					if _, err := src.ReadAt(buf[:s.run], base+int64(s.start+k*s.stride)); err != nil {
						return err
					}
					if _, err := w.Write(buf[:s.run]); err != nil {
						return err
					}
				}
			}
			written += s.run * s.count
			if progress != nil {
				progress(int64(written), total)
			}
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	ok = true
	return os.Rename(tmp, dstPath)
}

// FixedPath is where Fix writes the converted copy of path by default.
func FixedPath(path string) string {
	return strings.TrimSuffix(path, ".gguf") + ".sdcpp.gguf"
}
