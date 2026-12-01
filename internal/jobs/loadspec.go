package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// LoadSpec resolves a manifest's components to files for the worker.
// LoRAs are per job, not part of the load.
func LoadSpec(m *manifest.Manifest, base string, threads int) (engine.LoadSpec, error) {
	spec := engine.LoadSpec{Architecture: m.Architecture, Files: map[string][]string{}}
	if m.EngineOptions != nil {
		spec.Options = *m.EngineOptions
	}
	if spec.Options.Threads == 0 && threads > 0 {
		spec.Options.Threads = engine.Threads(threads)
	}
	for _, s := range manifest.Slots(m) {
		if strings.HasPrefix(s.Role, "lora:") || strings.HasPrefix(s.Role, "detector:") || s.Role == "upscaler" {
			// LoRAs, detectors and the highres upscaler are per job.
			continue
		}
		files, err := s.Path.Expand(base)
		if err != nil {
			return spec, fmt.Errorf("%s: %w", s.Role, err)
		}
		if len(files) == 0 && !s.Optional {
			return spec, fmt.Errorf("%s: no files", s.Role)
		}
		if len(files) > 0 {
			spec.Files[s.Role] = append(spec.Files[s.Role], files...)
		}
	}
	// A vision tower that is the text encoder file itself is already in it;
	// passed again, stable-diffusion.cpp reads it as a separate llama.cpp
	// mmproj and fails.
	if v, l := spec.Files["llm_vision"], spec.Files["llm"]; len(v) > 0 && len(l) > 0 && samePaths(v, l) {
		delete(spec.Files, "llm_vision")
	}
	return spec, nil
}

func samePaths(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if filepath.Clean(a[i]) != filepath.Clean(b[i]) {
			return false
		}
	}
	return true
}

// SpecKey identifies a load: two jobs with the same key reuse the loaded
// model.
func SpecKey(spec engine.LoadSpec) string {
	roles := make([]string, 0, len(spec.Files))
	for r := range spec.Files {
		roles = append(roles, r)
	}
	sort.Strings(roles)
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(spec.Architecture)
	for _, r := range roles {
		_ = enc.Encode([]any{r, spec.Files[r]})
	}
	_ = enc.Encode(spec.Options)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// ReloadReason explains why a new spec needs a reload, or "" when it
// doesn't.
func ReloadReason(old, cur engine.LoadSpec, oldKey string) string {
	if oldKey == "" {
		return ""
	}
	if old.Architecture != cur.Architecture {
		return "different model"
	}
	if old.Options != cur.Options {
		return "engine options changed"
	}
	if SpecKey(old) != SpecKey(cur) {
		return "model files changed"
	}
	return ""
}
