package editor

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// mlxComponentsSection edits an MLX manifest's model: one folder holding
// the transformer, text encoders and VAE. An earlier diffusion_model path
// is shown and moved to model on edit.
func mlxComponentsSection(s *store.Store, d *Draft) giode.Element {
	m := d.M
	cap, _ := engine.Lookup(m.Architecture)
	c := &m.Components
	ptr := "/components/model"
	if c.Model == nil && c.DiffusionModel != nil {
		ptr = "/components/diffusion_model"
	}
	folder := props.Folder(s, d.Key("/components/model"), "Model folder", dirOf(d.Path), d.AllIssues().At(ptr),
		func() string {
			if c.Model == nil && c.DiffusionModel != nil {
				return c.DiffusionModel.Path.String()
			}
			return pathOf(c.Model).String()
		},
		func(v string) {
			p := manifest.PathSpec{}
			if v != "" {
				p = manifest.File(v)
			}
			c.Model, c.DiffusionModel = setPath(c.Model, p), nil
			d.Changed()
		})
	help := giode.Text("A folder saved by mflux-save or downloaded from Hugging Face (transformer/, text_encoder/, vae/, …). Leave it empty to download the model named in MLX options.",
		giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})
	return components.Section("Model files", components.Badge(cap.Label, theme.ArchColor(m.Architecture)),
		folder, help, components.IssueList(d.Issues.Exactly("/components")))
}
