package wizard

import (
	"fmt"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/library"
	"crucible/internal/manifest"
)

// build turns the wizard's choices into a manifest file in dir.
func build(arch, name, dir string, files map[string]string) (string, error) {
	m := manifest.Template(arch)
	if m == nil {
		return "", fmt.Errorf("unknown architecture %q", arch)
	}
	if strings.TrimSpace(name) != "" {
		m.Name = strings.TrimSpace(name)
	}
	m.ID = library.Slug(m.Name)
	if m.ID == "" {
		m.ID = arch
	}
	rel := func(p string) manifest.PathSpec { return manifest.File(manifest.Relativize(dir, p)) }
	c := &m.Components
	if p := files["model"]; p != "" {
		c.Model = &manifest.Component{Path: rel(p)}
	} else if c.Model != nil {
		c.Model = nil
		c.DiffusionModel = &manifest.Component{Path: manifest.File("")}
	}
	if p := files["diffusion_model"]; p != "" {
		c.DiffusionModel = &manifest.Component{Path: rel(p)}
	}
	if p := files["audio_vae"]; p != "" {
		c.AudioVAE = &manifest.Component{Path: rel(p)}
	}
	if p := files["vae"]; p != "" {
		c.VAE = manifest.One(manifest.Component{Path: rel(p)})
	}
	for i := range c.TextEncoders {
		c.TextEncoders[i].Path = rel(files[c.TextEncoders[i].Role])
	}
	if caps, ok := engine.Lookup(arch); ok {
		for _, role := range caps.TextEncoders {
			if p := files[role]; p != "" && !hasRole(c.TextEncoders, role) {
				c.TextEncoders = append(c.TextEncoders, manifest.TextEncoder{Role: role, Path: rel(p), Optional: true})
			}
		}
	}
	manifest.PruneEmptyOptional(m)
	if p := files["preview_decoder"]; p != "" {
		c.PreviewDecoder = &manifest.Component{Path: rel(p), Optional: true}
	}
	path := library.NewPath(dir, m.ID)
	_, err := manifest.Save(path, m)
	return path, err
}

func hasRole(list []manifest.TextEncoder, role string) bool {
	for _, te := range list {
		if te.Role == role {
			return true
		}
	}
	return false
}
