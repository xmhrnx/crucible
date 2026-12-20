package manifest

import (
	"fmt"
	"strings"
)

// Slot is one component file reference with its role and JSON pointer.
type Slot struct {
	Role     string // "model", "diffusion_model", "vae", "clip_l", …, "preview_decoder", "lora:<id>"
	Pointer  string
	Path     PathSpec
	Optional bool
	// Download is where the file comes from, when the manifest says.
	Download *Download
	// Variant is the accelerator whose variant applied, or "".
	Variant string
}

func slot(role, ptr string, p PathSpec, d *Download, v map[string]*Variant, optional bool) Slot {
	p, d, key := pick(role, p, d, v)
	return Slot{Role: role, Pointer: ptr, Path: p, Optional: optional, Download: d, Variant: key}
}

// Slots lists every file reference in the manifest, resolved for the
// current machine (see SetEnv): the accelerator's variant applies, and a
// download without a path goes to the models folder. On the MLX backend
// only the model folder and LoRAs count: mflux takes the text encoders
// and VAE from the folder, so other components are left out (and aren't
// checked, downloaded or loaded) though the manifest keeps them.
func Slots(m *Manifest) []Slot {
	all := allSlots(m)
	if !m.IsMLX() {
		return all
	}
	out := all[:0]
	for _, s := range all {
		if s.Role == "model" || s.Role == "diffusion_model" || strings.HasPrefix(s.Role, "lora:") {
			out = append(out, s)
		}
	}
	return out
}

func allSlots(m *Manifest) []Slot {
	c := m.Components
	var out []Slot
	if c.Model != nil {
		out = append(out, slot("model", "/components/model", c.Model.Path, c.Model.Download, c.Model.Variants, c.Model.Optional))
	}
	if c.DiffusionModel != nil {
		out = append(out, slot("diffusion_model", "/components/diffusion_model", c.DiffusionModel.Path, c.DiffusionModel.Download, c.DiffusionModel.Variants, c.DiffusionModel.Optional))
	}
	for i, v := range c.VAE.Items {
		p := "/components/vae"
		if len(c.VAE.Items) > 1 || c.VAE.array {
			p = fmt.Sprintf("/components/vae/%d", i)
		}
		out = append(out, slot("vae", p, v.Path, v.Download, v.Variants, v.Optional))
	}
	if a := c.AudioVAE; a != nil {
		out = append(out, slot("audio_vae", "/components/audio_vae", a.Path, a.Download, a.Variants, a.Optional))
	}
	for i, te := range c.TextEncoders {
		out = append(out, slot(te.Role, fmt.Sprintf("/components/text_encoders/%d", i), te.Path, te.Download, te.Variants, te.Optional))
	}
	if c.PreviewDecoder != nil {
		out = append(out, slot("preview_decoder", "/components/preview_decoder", c.PreviewDecoder.Path, c.PreviewDecoder.Download, c.PreviewDecoder.Variants, c.PreviewDecoder.Optional))
	}
	if c.Upscaler != nil {
		out = append(out, slot("upscaler", "/components/upscaler", c.Upscaler.Path, c.Upscaler.Download, c.Upscaler.Variants, c.Upscaler.Optional))
	}
	for i, d := range c.Detectors {
		dp := PathSpec{}
		if d.Path != "" {
			dp = File(d.Path)
		}
		out = append(out, slot("detector:"+d.ID, fmt.Sprintf("/components/detectors/%d", i), dp, d.Download, nil, false))
	}
	for i, l := range c.LoRAs {
		lp := PathSpec{}
		if l.Path != "" {
			lp = File(l.Path)
		}
		out = append(out, slot("lora:"+l.ID, fmt.Sprintf("/components/loras/%d", i), lp, l.Download, nil, false))
	}
	return out
}
