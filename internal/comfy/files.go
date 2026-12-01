package comfy

import (
	"os"
	"path/filepath"
	"strings"
)

// roleFolders are the models-folder subfolders ComfyUI looks in per kind
// of file; the first is where Crucible downloads to.
var roleFolders = map[string][]string{
	"checkpoint":   {"checkpoints"},
	"diffusion":    {"diffusion_models", "unet"},
	"text_encoder": {"text_encoders", "clip"},
	"vae":          {"vae"},
	"lora":         {"loras"},
	"upscaler":     {"upscale_models"},
	"detector":     {"ultralytics"},
	"approx":       {"vae_approx"},
}

// files finds model files by their ComfyUI names in the given models
// folders, remembering what it couldn't find.
type files struct {
	roots   []string
	missing []string
}

// find returns the file's path: where it exists, else where it would be
// in the first models folder. ComfyUI names use forward slashes, also on
// Windows, and may include subfolders ("SDXL/model.safetensors").
func (f *files) find(kind, name string) string {
	if name == "" {
		return ""
	}
	rel := filepath.FromSlash(strings.ReplaceAll(name, "\\", "/"))
	if filepath.IsAbs(rel) {
		return rel
	}
	for _, root := range f.roots {
		for _, sub := range roleFolders[kind] {
			p := filepath.Join(root, sub, rel)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	f.missing = append(f.missing, name)
	if len(f.roots) == 0 {
		return filepath.ToSlash(filepath.Join(roleFolders[kind][0], rel))
	}
	return filepath.Join(f.roots[0], roleFolders[kind][0], rel)
}

// exists reports whether find located the file.
func (f *files) exists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
