package wizard

import (
	"slices"

	"crucible/internal/engine"
)

// slot is a file the wizard asks for.
type slot struct {
	role, label string
	optional    bool
}

var roleLabels = map[string]string{
	"model": "Checkpoint", "diffusion_model": "Diffusion model", "vae": "VAE", "clip_l": "CLIP-L", "clip_g": "CLIP-G",
	"embeddings_connectors": "Text connector (P-H3 or ClipProj)", "clip_vision": "CLIP Vision", "t5xxl": "T5-XXL", "llm": "Language model", "llm_vision": "Vision tower (mmproj)", "preview_decoder": "Preview decoder",
}

// slotsFor lists the files an architecture needs. Single-file
// architectures ask for the checkpoint only; the editor can split it.
func slotsFor(c engine.Capability) []slot {
	if c.SingleFile {
		return []slot{{"model", roleLabels["model"], false}, {"vae", roleLabels["vae"], true}, {"preview_decoder", roleLabels["preview_decoder"], true}}
	}
	out := []slot{{"diffusion_model", roleLabels["diffusion_model"], false}, {"vae", roleLabels["vae"], false}}
	if c.Audio {
		out = append(out, slot{"audio_vae", "Audio VAE", false})
	}
	for _, r := range c.TextEncoders {
		label := roleLabels[r]
		switch c.Key {
		case "hunyuan-video-1.5":
			if r == "t5xxl" {
				label = "ByT5 Small GlyphXL"
			} else {
				label = "Qwen2.5-VL 7B"
			}
		case "z-image", "z-image-turbo":
			label = "Qwen3 4B"
		case "wan":
			if r == "t5xxl" {
				label = "UMT5-XXL"
			}
		}
		out = append(out, slot{r, label, !contains(c.RequiredRoles, r)})
	}
	return append(out, slot{"preview_decoder", roleLabels["preview_decoder"], true})
}

func contains(list []string, s string) bool {
	return slices.Contains(list, s)
}
