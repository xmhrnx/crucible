package detector

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// Prepare returns a detector file stable-diffusion.cpp can load. A .pt
// checkpoint is converted once, next to it when that folder is writable,
// else in the user cache; converted reports a conversion just now.
func Prepare(path string) (file string, converted bool, err error) {
	if !strings.EqualFold(filepath.Ext(path), ".pt") {
		return path, false, nil
	}
	src, err := os.Stat(path)
	if err != nil {
		return "", false, err
	}
	for _, out := range candidates(path) {
		if st, err := os.Stat(out); err == nil && !st.ModTime().Before(src.ModTime()) {
			return out, false, nil
		}
	}
	var last error
	for _, out := range candidates(path) {
		if _, err := Convert(path, out); err != nil {
			last = err
			continue
		}
		return out, true, nil
	}
	return "", false, last
}

func candidates(path string) []string {
	out := []string{strings.TrimSuffix(path, filepath.Ext(path)) + ".safetensors"}
	if dir, err := os.UserCacheDir(); err == nil {
		abs, _ := filepath.Abs(path)
		sum := sha256.Sum256([]byte(abs))
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + "-" + hex.EncodeToString(sum[:4]) + ".safetensors"
		out = append(out, filepath.Join(dir, "Crucible", "detectors", name))
	}
	return out
}
