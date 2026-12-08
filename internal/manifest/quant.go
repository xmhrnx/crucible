package manifest

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// FixUseTorch marks a file only the PyTorch backend (ComfyUI's engine)
// can load.
const FixUseTorch = "use_torch"

// sdcppQuant are the ComfyUI quantization formats stable-diffusion.cpp
// loads (its safetensors reader handles these comfy_quant formats and FP8
// with a per-tensor scale).
var sdcppQuant = map[string]bool{
	"int8_tensorwise": true, "convrot_w4a4": true, "asym_w4a8_int8": true,
	"float8_e4m3fn": true, "float8_e5m2": true,
}

var quantNames = map[string]string{
	"nvfp4": "NVFP4", "mxfp8": "MXFP8", "w6a8_int8": "W6A8",
}

var quantCache sync.Map // path|size|mtime → []string

// ComfyQuantFormats lists the formats of a safetensors file quantized the
// ComfyUI way (a ".comfy_quant" JSON entry per layer): "nvfp4",
// "int8_tensorwise", … Other files give none.
func ComfyQuantFormats(path string) ([]string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".safetensors") {
		return nil, nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())
	if v, ok := quantCache.Load(key); ok {
		if formats, ok := v.([]string); ok {
			return formats, nil
		}
	}
	formats, err := readComfyQuant(path)
	if err == nil {
		quantCache.Store(key, formats)
	}
	return formats, err
}

func readComfyQuant(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var n uint64
	if err := binary.Read(f, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if n > 256<<20 {
		return nil, fmt.Errorf("%s: safetensors header of %d bytes", filepath.Base(path), n)
	}
	var header map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(f, int64(n))).Decode(&header); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for name, raw := range header {
		if !strings.HasSuffix(name, ".comfy_quant") {
			continue
		}
		var t struct {
			Offsets [2]int64 `json:"data_offsets"`
		}
		if json.Unmarshal(raw, &t) != nil || t.Offsets[1]-t.Offsets[0] > 4096 || t.Offsets[1] <= t.Offsets[0] {
			continue
		}
		buf := make([]byte, t.Offsets[1]-t.Offsets[0])
		if _, err := f.ReadAt(buf, 8+int64(n)+t.Offsets[0]); err != nil {
			continue
		}
		var conf struct {
			Format string `json:"format"`
		}
		if json.Unmarshal(buf, &conf) == nil && conf.Format != "" {
			seen[conf.Format] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// checkQuant flags quantization formats the manifest's backend can't run.
func checkQuant(is *Issues, m *Manifest, slot Slot, file string) {
	formats, _ := ComfyQuantFormats(file)
	var unsupported []string
	for _, f := range formats {
		if !sdcppQuant[f] {
			name := quantNames[f]
			if name == "" {
				name = f
			}
			unsupported = append(unsupported, name)
		}
	}
	if len(unsupported) == 0 {
		return
	}
	kinds := strings.Join(unsupported, ", ")
	if m.Backend != "torch" {
		*is = append(*is, Issue{Path: slot.Pointer + "/path", Severity: Error, Fix: FixUseTorch,
			Message: fmt.Sprintf("stable-diffusion.cpp can't load %s: it's quantized as %s, a ComfyUI format. The PyTorch backend (ComfyUI's engine) runs it; or use a GGUF or INT8 version of the model",
				filepath.Base(file), kinds)})
		return
	}
	if acc := CurrentEnv().Accelerator; acc != "" && acc != "cuda" && strings.Contains(kinds, "NVFP4") {
		is.add(Warning, slot.Pointer+"/path", "%s is NVFP4, which runs natively on NVIDIA RTX 50-series GPUs; here ComfyUI expands it at load, using more memory and time", filepath.Base(file))
	}
}
