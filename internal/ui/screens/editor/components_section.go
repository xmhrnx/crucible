package editor

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

var roleHelp = map[string]string{
	"clip_l": "CLIP-L text encoder", "clip_g": "CLIP-G text encoder", "t5xxl": "T5-XXL text encoder",
	"llm": "Language-model text encoder (Qwen2.5-VL for Qwen-Image, Qwen3-VL for MiniMax H3)", "llm_vision": "Vision tower of the language model (the mmproj file); only needed when it isn't inside the text encoder file",
	"clip_vision": "CLIP vision encoder",
}

// componentsSection edits the model files the architecture needs.
func componentsSection(s *store.Store, d *Draft) giode.Element {
	if d.M.IsMLX() {
		return mlxComponentsSection(s, d)
	}
	m := d.M
	cap, _ := engine.Lookup(m.Architecture)
	c := &m.Components
	rows := []giode.Element{}
	// A model path on an architecture without single-file checkpoints
	// (left by the MLX folder, an import) still shows, so it can be cleared.
	if cap.SingleFile || c.Model != nil {
		rows = append(rows, componentSlot(s, d, "/components/model", "Checkpoint (all-in-one)", "A single file with UNet, VAE and text encoders. Leave empty to use separate files.",
			func() manifest.PathSpec { return pathOf(c.Model) },
			func(p manifest.PathSpec) { c.Model = setPath(c.Model, p) }))
	}
	if !cap.SingleFile || c.Model == nil {
		rows = append(rows, componentSlot(s, d, "/components/diffusion_model", "Diffusion model", "The UNet or DiT weights, GGUF or safetensors.",
			func() manifest.PathSpec { return pathOf(c.DiffusionModel) },
			func(p manifest.PathSpec) { c.DiffusionModel = setPath(c.DiffusionModel, p) }))
	}
	rows = append(rows, componentSlot(s, d, "/components/vae", "VAE", "Decodes latents to pixels.",
		func() manifest.PathSpec {
			if len(c.VAE.Items) == 0 {
				return manifest.PathSpec{}
			}
			return c.VAE.Items[0].Path
		},
		func(p manifest.PathSpec) {
			if p.IsEmpty() {
				c.VAE = manifest.ComponentList{}
				return
			}
			if len(c.VAE.Items) == 0 {
				c.VAE = manifest.One(manifest.Component{})
			}
			c.VAE.Items[0].Path = p
		}))
	if c.Model == nil || !cap.SingleFile {
		for _, role := range cap.TextEncoders {
			idx := encoderIndex(m, role)
			// A role not in the manifest yet gets a pointer no issue uses,
			// so it doesn't show the other encoders' issues.
			ptr := "/components/text_encoders/new-" + role
			if idx >= 0 {
				ptr = fmt.Sprintf("/components/text_encoders/%d", idx)
			}
			label := "Text encoder · " + role
			if role == "llm_vision" {
				label = "Vision tower (mmproj)"
			}
			if !required(cap, role) {
				label += " (optional)"
			}
			rows = append(rows, componentSlot(s, d, ptr, label, roleHelp[role],
				func() manifest.PathSpec {
					if i := encoderIndex(m, role); i >= 0 {
						return c.TextEncoders[i].Path
					}
					return manifest.PathSpec{}
				},
				func(p manifest.PathSpec) {
					i := encoderIndex(m, role)
					switch {
					case i >= 0 && p.IsEmpty() && !required(cap, role):
						c.TextEncoders = append(c.TextEncoders[:i], c.TextEncoders[i+1:]...)
					case i >= 0:
						c.TextEncoders[i].Path = p
					case !p.IsEmpty():
						c.TextEncoders = append(c.TextEncoders, manifest.TextEncoder{Role: role, Path: p, Optional: !required(cap, role)})
					}
				}))
		}
	}
	rows = append(rows, componentSlot(s, d, "/components/preview_decoder", "Preview decoder (optional)", "A tiny decoder (TAESD) for the live preview while sampling.",
		func() manifest.PathSpec { return pathOf(c.PreviewDecoder) },
		func(p manifest.PathSpec) {
			c.PreviewDecoder = setPath(c.PreviewDecoder, p)
			if c.PreviewDecoder != nil {
				c.PreviewDecoder.Optional = true
			}
		}))
	rows = append(rows, componentSlot(s, d, "/components/upscaler", "Upscaler model (optional)", "An image upscaler (ESRGAN, 4x-UltraSharp, …) for the highres pass.",
		func() manifest.PathSpec { return pathOf(c.Upscaler) },
		func(p manifest.PathSpec) {
			c.Upscaler = setPath(c.Upscaler, p)
			if c.Upscaler != nil {
				c.Upscaler.Optional = true
			}
		}))
	return components.Section("Model files", components.Badge(cap.Label, theme.ArchColor(m.Architecture)),
		append(rows, components.IssueList(d.Issues.Exactly("/components")))...)
}

func pathOf(c *manifest.Component) manifest.PathSpec {
	if c == nil {
		return manifest.PathSpec{}
	}
	return c.Path
}

// setPath sets a component's path, dropping the component when emptied.
func setPath(c *manifest.Component, p manifest.PathSpec) *manifest.Component {
	if p.IsEmpty() {
		return nil
	}
	if c == nil {
		c = &manifest.Component{}
	}
	c.Path = p
	return c
}

func encoderIndex(m *manifest.Manifest, role string) int {
	for i, te := range m.Components.TextEncoders {
		if te.Role == role {
			return i
		}
	}
	return -1
}

func required(cap engine.Capability, role string) bool {
	for _, r := range cap.RequiredRoles {
		if r == role {
			return true
		}
	}
	return false
}
