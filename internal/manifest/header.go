package manifest

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/engine"
)

// FileInfo is what a light header read finds in a model file.
type FileInfo struct {
	Format       string // "gguf", "safetensors" or ""
	Architecture string // GGUF general.architecture, when present
	Tensors      []string
}

// ReadHeader reads tensor names (and the GGUF architecture key) without
// loading weights. It reads at most a few MB.
func ReadHeader(path string) (FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return FileInfo{}, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	magic, err := r.Peek(4)
	if err != nil {
		return FileInfo{}, err
	}
	if string(magic) == "GGUF" {
		return readGGUF(r)
	}
	if strings.EqualFold(filepath.Ext(path), ".safetensors") {
		return readSafetensors(r)
	}
	return FileInfo{}, nil
}

func readSafetensors(r io.Reader) (FileInfo, error) {
	var n uint64
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return FileInfo{}, err
	}
	if n > 64<<20 {
		return FileInfo{}, fmt.Errorf("safetensors header too large (%d bytes)", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return FileInfo{}, err
	}
	var hdr map[string]json.RawMessage
	if err := json.Unmarshal(buf, &hdr); err != nil {
		return FileInfo{}, fmt.Errorf("safetensors header: %w", err)
	}
	info := FileInfo{Format: "safetensors"}
	for k := range hdr {
		if k != "__metadata__" {
			info.Tensors = append(info.Tensors, k)
		}
	}
	return info, nil
}

func readGGUF(r io.Reader) (FileInfo, error) {
	var hdr struct {
		Magic   [4]byte
		Version uint32
		Tensors uint64
		KVs     uint64
	}
	if err := binary.Read(r, binary.LittleEndian, &hdr); err != nil {
		return FileInfo{}, err
	}
	if hdr.Version < 2 || hdr.KVs > 1<<16 || hdr.Tensors > 1<<20 {
		return FileInfo{}, fmt.Errorf("unsupported GGUF version %d", hdr.Version)
	}
	info := FileInfo{Format: "gguf"}
	for i := uint64(0); i < hdr.KVs; i++ {
		key, err := ggufString(r)
		if err != nil {
			return info, err
		}
		var typ uint32
		if err := binary.Read(r, binary.LittleEndian, &typ); err != nil {
			return info, err
		}
		val, err := ggufValue(r, typ)
		if err != nil {
			return info, err
		}
		if key == "general.architecture" {
			info.Architecture, _ = val.(string)
		}
	}
	for i := uint64(0); i < hdr.Tensors; i++ {
		name, err := ggufString(r)
		if err != nil {
			return info, err
		}
		var dims uint32
		if err := binary.Read(r, binary.LittleEndian, &dims); err != nil {
			return info, err
		}
		// dims × uint64, type uint32, offset uint64
		if _, err := io.CopyN(io.Discard, r, int64(dims)*8+4+8); err != nil {
			return info, err
		}
		info.Tensors = append(info.Tensors, name)
	}
	return info, nil
}

func ggufString(r io.Reader) (string, error) {
	var n uint64
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return "", err
	}
	if n > 1<<20 {
		return "", fmt.Errorf("GGUF string too long")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return string(b), err
}

var ggufSizes = map[uint32]int64{0: 1, 1: 1, 2: 2, 3: 2, 4: 4, 5: 4, 6: 4, 7: 1, 10: 8, 11: 8, 12: 8}

func ggufValue(r io.Reader, typ uint32) (any, error) {
	switch typ {
	case 8:
		return ggufString(r)
	case 9:
		var elem uint32
		var n uint64
		if err := binary.Read(r, binary.LittleEndian, &elem); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
			return nil, err
		}
		for i := uint64(0); i < n; i++ {
			if _, err := ggufValue(r, elem); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	size, ok := ggufSizes[typ]
	if !ok {
		return nil, fmt.Errorf("unknown GGUF value type %d", typ)
	}
	_, err := io.CopyN(io.Discard, r, size)
	return nil, err
}

// CheckHeader returns a warning when a diffusion model file's tensor
// names don't look like the architecture, or "" when it looks fine or
// can't be told.
func CheckHeader(path, role string, cap engine.Capability) string {
	if role != "model" && role != "diffusion_model" {
		return ""
	}
	info, err := ReadHeader(path)
	if err != nil {
		return fmt.Sprintf("couldn't read the header of %s: %v", filepath.Base(path), err)
	}
	if info.Format == "" || len(cap.HeaderSignature) == 0 || len(info.Tensors) == 0 {
		return ""
	}
	for _, t := range info.Tensors {
		for _, sig := range cap.HeaderSignature {
			if strings.Contains(t, sig) {
				return ""
			}
		}
	}
	return fmt.Sprintf("%s doesn't look like a %s model (no %s tensors)", filepath.Base(path), cap.Label, strings.Join(cap.HeaderSignature, " / "))
}
