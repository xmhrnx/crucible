package manifest

import "fmt"

// Slot is one component file reference with its role and JSON pointer.
type Slot struct {
	Role     string // "model", "diffusion_model", "vae", "clip_l", …, "preview_decoder", "lora:<id>"
	Pointer  string
	Path     PathSpec
	Optional bool
}

// Slots lists every file reference in the manifest.
func Slots(m *Manifest) []Slot {
	c := m.Components
	var out []Slot
	if c.Model != nil {
		out = append(out, Slot{"model", "/components/model", c.Model.Path, c.Model.Optional})
	}
	if c.DiffusionModel != nil {
		out = append(out, Slot{"diffusion_model", "/components/diffusion_model", c.DiffusionModel.Path, c.DiffusionModel.Optional})
	}
	for i, v := range c.VAE.Items {
		p := "/components/vae"
		if len(c.VAE.Items) > 1 || c.VAE.array {
			p = fmt.Sprintf("/components/vae/%d", i)
		}
		out = append(out, Slot{"vae", p, v.Path, v.Optional})
	}
	for i, te := range c.TextEncoders {
		out = append(out, Slot{te.Role, fmt.Sprintf("/components/text_encoders/%d", i), te.Path, te.Optional})
	}
	if c.PreviewDecoder != nil {
		out = append(out, Slot{"preview_decoder", "/components/preview_decoder", c.PreviewDecoder.Path, c.PreviewDecoder.Optional})
	}
	for i, l := range c.LoRAs {
		out = append(out, Slot{"lora:" + l.ID, fmt.Sprintf("/components/loras/%d", i), File(l.Path), false})
	}
	return out
}
