package workflow

import (
	"path/filepath"
	"strings"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
)

// iOS can move the app container during an upgrade. Restrict rebasing to
// paths in the app's own data directories, leaving prompt strings and
// remote model URIs untouched.
func MobilePath(root, path string, dirs ...string) string {
	pathSlashes := filepath.ToSlash(path)
	if !filepath.IsAbs(path) {
		return path
	}
	for _, dir := range dirs {
		marker := "/" + dir + "/"
		if i := strings.LastIndex(pathSlashes, marker); i >= 0 {
			if rel := filepath.FromSlash(pathSlashes[i+len(marker):]); filepath.IsLocal(rel) {
				return filepath.Join(root, dir, rel)
			}
		}
	}
	return path
}

func RestoreMobileFiles(root string, m *manifest.Manifest, v jobs.Values) {
	move := func(path string) string { return MobilePath(root, path, "workflows", "outputs", "models") }
	for _, in := range m.Inputs {
		switch value := v[in.ID].(type) {
		case jobs.ImageValue:
			for i, old := range value.Paths {
				path := move(old)
				if override, ok := value.PerImage[old]; ok && path != old {
					delete(value.PerImage, old)
					value.PerImage[path] = override
				}
				value.Paths[i] = path
			}
		case []jobs.LoRAValue:
			for i, l := range value {
				value[i].Path = move(l.Path)
			}
		case string:
			if in.Type == manifest.TypeMask {
				v[in.ID] = move(value)
			}
		}
	}
}
