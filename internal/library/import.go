package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/manifest"
)

// Import copies a manifest file into dir. Relative component paths are
// rewritten as absolute paths against the file's original folder, so they
// keep pointing at the same model files. A file that doesn't parse is
// copied as is, to be fixed in the editor. It returns the new path.
func Import(src, dir string) (string, error) {
	doc, err := manifest.Load(src)
	if err != nil {
		return "", err
	}
	if doc.Manifest == nil {
		dest := NewPath(dir, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
		return dest, manifest.WriteAtomic(dest, doc.Raw)
	}
	m := manifest.Clone(doc.Manifest)
	abs := func(p manifest.PathSpec) manifest.PathSpec {
		if p.IsDir() {
			p.Dir = filepath.ToSlash(manifest.ResolvePath(doc.Dir(), p.Dir))
			return p
		}
		for i, f := range p.Files {
			if f != "" {
				p.Files[i] = filepath.ToSlash(manifest.ResolvePath(doc.Dir(), f))
			}
		}
		return p
	}
	c := &m.Components
	if c.Model != nil {
		c.Model.Path = abs(c.Model.Path)
	}
	if c.DiffusionModel != nil {
		c.DiffusionModel.Path = abs(c.DiffusionModel.Path)
	}
	for i := range c.VAE.Items {
		c.VAE.Items[i].Path = abs(c.VAE.Items[i].Path)
	}
	for i := range c.TextEncoders {
		c.TextEncoders[i].Path = abs(c.TextEncoders[i].Path)
	}
	if c.AudioVAE != nil {
		c.AudioVAE.Path = abs(c.AudioVAE.Path)
	}
	if c.PreviewDecoder != nil {
		c.PreviewDecoder.Path = abs(c.PreviewDecoder.Path)
	}
	if c.Upscaler != nil {
		c.Upscaler.Path = abs(c.Upscaler.Path)
	}
	for i := range c.Detectors {
		if c.Detectors[i].Path != "" {
			c.Detectors[i].Path = abs(manifest.File(c.Detectors[i].Path)).Files[0]
		}
	}
	for i := range c.LoRAs {
		c.LoRAs[i].Path = abs(manifest.File(c.LoRAs[i].Path)).Files[0]
	}
	id := m.ID
	if id == "" {
		id = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}
	dest := NewPath(dir, id)
	if same, _ := filepath.Abs(src); same == dest {
		return "", fmt.Errorf("%s is already in the manifest folder", filepath.Base(src))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	_, err = manifest.Save(dest, m)
	return dest, err
}
