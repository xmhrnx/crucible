package wizard

import "crucible/internal/engine"

// slot is a file the wizard asks for.
type slot struct {
	role, label string
	optional    bool
}

var roleLabels = map[string]string{
	"model": "Checkpoint", "diffusion_model": "Diffusion model", "vae": "VAE", "clip_l": "CLIP-L", "clip_g": "CLIP-G",
	"t5xxl": "T5-XXL", "llm": "Language model", "llm_vision": "Vision tower (mmproj)", "preview_decoder": "Preview decoder",
}

// slotsFor lists the files an architecture needs. Single-file
// architectures ask for the checkpoint only; the editor can split it.
func slotsFor(c engine.Capability) []slot {
	if c.SingleFile {
		return []slot{{"model", roleLabels["model"], false}, {"vae", roleLabels["vae"], true}, {"preview_decoder", roleLabels["preview_decoder"], true}}
	}
	out := []slot{{"diffusion_model", roleLabels["diffusion_model"], false}, {"vae", roleLabels["vae"], false}}
	for _, r := range c.TextEncoders {
		out = append(out, slot{r, roleLabels[r], !contains(c.RequiredRoles, r)})
	}
	return append(out, slot{"preview_decoder", roleLabels["preview_decoder"], true})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
