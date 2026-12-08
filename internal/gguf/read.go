// Package gguf reads GGUF headers and rewrites files whose tensors were
// stored the ComfyUI-GGUF way, so stable-diffusion.cpp can load them.
package gguf

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
)

// Value types in the GGUF key/value section.
const (
	tUint8 uint32 = iota
	tInt8
	tUint16
	tInt16
	tUint32
	tInt32
	tFloat32
	tBool
	tString
	tArray
	tUint64
	tInt64
	tFloat64
)

var scalarSize = map[uint32]int{tUint8: 1, tInt8: 1, tUint16: 2, tInt16: 2, tUint32: 4, tInt32: 4, tFloat32: 4, tBool: 1, tUint64: 8, tInt64: 8, tFloat64: 8}

// KV is one metadata entry; Raw is its encoded value (type tag excluded),
// kept so a rewrite copies it byte for byte.
type KV struct {
	Key  string
	Type uint32
	Raw  []byte
}

// Tensor is one entry of the tensor index. Dims are GGUF order: the
// fastest-moving dimension first.
type Tensor struct {
	Name   string
	Dims   []uint64
	Type   uint32
	Offset uint64 // from the start of the data section
}

// File is a parsed GGUF header.
type File struct {
	Version   uint32
	KVs       []KV
	Tensors   []Tensor
	Alignment uint64
	DataStart int64 // absolute offset of the data section
}

// Open parses a GGUF file's header.
func Open(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cr := &countingReader{r: bufio.NewReaderSize(f, 1<<20)}
	g, err := parse(cr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	g.DataStart = align(cr.n, int64(g.Alignment))
	return g, nil
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func parse(r io.Reader) (*File, error) {
	var magic [4]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil {
		return nil, err
	}
	if string(magic[:]) != "GGUF" {
		return nil, errors.New("not a GGUF file")
	}
	g := &File{Alignment: 32}
	var nTensors, nKV uint64
	for _, v := range []any{&g.Version, &nTensors, &nKV} {
		if err := binary.Read(r, binary.LittleEndian, v); err != nil {
			return nil, err
		}
	}
	if g.Version < 2 || nKV > 1<<20 || nTensors > 1<<24 {
		return nil, fmt.Errorf("unsupported GGUF header (version %d)", g.Version)
	}
	// Offsets and sizes below become int64 file positions; a corrupt
	// header must fail here rather than turn into negative offsets.
	const maxOffset = 1 << 50
	for range nKV {
		key, err := readString(r)
		if err != nil {
			return nil, err
		}
		var typ uint32
		if err := binary.Read(r, binary.LittleEndian, &typ); err != nil {
			return nil, err
		}
		raw, err := readValue(r, typ)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		g.KVs = append(g.KVs, KV{key, typ, raw})
		if key == "general.alignment" && typ == tUint32 {
			g.Alignment = uint64(binary.LittleEndian.Uint32(raw))
			if g.Alignment == 0 || g.Alignment > 1<<20 {
				return nil, fmt.Errorf("bad alignment %d", g.Alignment)
			}
		}
	}
	for range nTensors {
		var t Tensor
		var err error
		if t.Name, err = readString(r); err != nil {
			return nil, err
		}
		var nd uint32
		if err := binary.Read(r, binary.LittleEndian, &nd); err != nil {
			return nil, err
		}
		if nd > 8 {
			return nil, fmt.Errorf("tensor %s has %d dimensions", t.Name, nd)
		}
		t.Dims = make([]uint64, nd)
		if err := binary.Read(r, binary.LittleEndian, t.Dims); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.LittleEndian, &t.Type); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.LittleEndian, &t.Offset); err != nil {
			return nil, err
		}
		if t.Offset > maxOffset || slices.ContainsFunc(t.Dims, func(d uint64) bool { return d > maxOffset }) {
			return nil, fmt.Errorf("tensor %s has an impossible offset or shape", t.Name)
		}
		g.Tensors = append(g.Tensors, t)
	}
	return g, nil
}

func readString(r io.Reader) (string, error) {
	var n uint64
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return "", err
	}
	if n > 1<<26 {
		return "", errors.New("string too long")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return string(b), err
}

// maxArrayBytes bounds a metadata array so a corrupt length can't
// allocate the machine's memory away. Real arrays (tokenizer vocabularies)
// stay far below it.
const maxArrayBytes = 1 << 28

// readValue returns a value's encoded bytes.
func readValue(r io.Reader, typ uint32) ([]byte, error) {
	if n, ok := scalarSize[typ]; ok {
		b := make([]byte, n)
		_, err := io.ReadFull(r, b)
		return b, err
	}
	switch typ {
	case tString:
		s, err := readString(r)
		if err != nil {
			return nil, err
		}
		return appendString(nil, s), nil
	case tArray:
		var hdr [12]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return nil, err
		}
		et := binary.LittleEndian.Uint32(hdr[:4])
		n := binary.LittleEndian.Uint64(hdr[4:])
		if n > maxArrayBytes {
			return nil, errors.New("array too long")
		}
		out := append([]byte{}, hdr[:]...)
		if sz, ok := scalarSize[et]; ok {
			if n*uint64(sz) > maxArrayBytes {
				return nil, errors.New("array too long")
			}
			b := make([]byte, int(n)*sz)
			if _, err := io.ReadFull(r, b); err != nil {
				return nil, err
			}
			return append(out, b...), nil
		}
		for range n {
			v, err := readValue(r, et)
			if err != nil {
				return nil, err
			}
			out = append(out, v...)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown value type %d", typ)
}

func appendString(b []byte, s string) []byte {
	b = binary.LittleEndian.AppendUint64(b, uint64(len(s)))
	return append(b, s...)
}

func align(n, a int64) int64 {
	if a <= 0 {
		return n
	}
	return (n + a - 1) / a * a
}

// Ints decodes an integer array value.
func (kv KV) Ints() ([]int64, bool) {
	if kv.Type != tArray || len(kv.Raw) < 12 {
		return nil, false
	}
	et := binary.LittleEndian.Uint32(kv.Raw[:4])
	body := kv.Raw[12:]
	var sz int
	switch et {
	case tInt32, tUint32:
		sz = 4
	case tInt64, tUint64:
		sz = 8
	default:
		return nil, false
	}
	n64 := binary.LittleEndian.Uint64(kv.Raw[4:12])
	if n64 > uint64(len(body)/sz) {
		return nil, false
	}
	n := int(n64)
	out := make([]int64, 0, n)
	for i := range n {
		switch et {
		case tInt32:
			out = append(out, int64(int32(binary.LittleEndian.Uint32(body[i*4:]))))
		case tUint32:
			out = append(out, int64(binary.LittleEndian.Uint32(body[i*4:])))
		case tInt64, tUint64:
			out = append(out, int64(binary.LittleEndian.Uint64(body[i*8:])))
		default:
			return nil, false
		}
	}
	return out, true
}
