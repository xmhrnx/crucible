package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// mlxComponentsSection edits an MLX manifest's model: one folder holding
// the transformer, text encoders and VAE. The folder goes in the field the
// other backends use for the main model (diffusion_model unless the
// architecture takes single-file checkpoints), so switching back shows it.
func mlxComponentsSection(s *store.Store, d *Draft) giode.Element {
	m := d.M
	caps, _ := engine.Lookup(m.Architecture)
	c := &m.Components
	useModel := c.Model != nil || (caps.SingleFile && c.DiffusionModel == nil)
	ptr := "/components/diffusion_model"
	if useModel {
		ptr = "/components/model"
	}
	folder := props.Folder(s, d.Key("/components/mlx-folder"), "Model folder", dirOf(d.Path), d.AllIssues().At(ptr),
		func() string {
			if useModel {
				return pathOf(c.Model).String()
			}
			return pathOf(c.DiffusionModel).String()
		},
		func(v string) {
			p := manifest.PathSpec{}
			if v != "" {
				p = manifest.File(v)
			}
			if useModel {
				c.Model = setPath(c.Model, p)
			} else {
				c.DiffusionModel = setPath(c.DiffusionModel, p)
			}
			d.Changed()
		})
	help := giode.Text("A folder saved by mflux-save or downloaded from Hugging Face (transformer/, text_encoder/, vae/, …). "+
		"mflux takes the text encoder and VAE from this folder, so they have no fields here; to use your own, build the folder with them. "+
		"The text encoder and VAE set for the other backends are kept. Leave the folder empty to download the model named in MLX options.",
		giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})
	return components.Section("Model files", components.Badge(caps.Label, theme.ArchColor(m.Architecture)),
		folder, help, components.IssueList(d.Issues.Exactly("/components")))
}
