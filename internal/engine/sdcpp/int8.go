package sdcpp

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// textEncoderRoles are the components sd.cpp's "te" backend assignment
// covers.
var textEncoderRoles = []string{"clip_l", "clip_g", "t5xxl", "llm", "llm_vision"}

// int8Weights reports a safetensors file with INT8 weights (ComfyUI's
// int8 tensorwise and convrot formats).
func int8Weights(path string) (bool, error) {
	if !strings.EqualFold(filepath.Ext(path), ".safetensors") {
		return false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var n uint64
	if err := binary.Read(f, binary.LittleEndian, &n); err != nil {
		return false, err
	}
	if n > 256<<20 {
		return false, fmt.Errorf("%s: safetensors header of %d bytes", filepath.Base(path), n)
	}
	var header map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(f, int64(n))).Decode(&header); err != nil {
		return false, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	for name, raw := range header {
		if name == "__metadata__" {
			continue
		}
		var t struct {
			Dtype string `json:"dtype"`
		}
		if json.Unmarshal(raw, &t) == nil && t.Dtype == "I8" {
			return true, nil
		}
	}
	return false, nil
}

// int8TextEncoder reports an INT8 text encoder file in a load spec.
func int8TextEncoder(files map[string][]string) (string, bool) {
	for _, role := range textEncoderRoles {
		for _, f := range files[role] {
			if ok, _ := int8Weights(f); ok {
				return f, true
			}
		}
	}
	return "", false
}
