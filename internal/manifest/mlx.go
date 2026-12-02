package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// MLXArchitectures are the architectures the MLX backend (mflux) runs.
var MLXArchitectures = []string{"flux-dev", "flux-kontext", "qwen-image", "qwen-image-edit"}

// UsesSDCpp reports whether stable-diffusion.cpp runs the manifest.
func (m *Manifest) UsesSDCpp() bool { return m.Backend == "" || m.Backend == "sdcpp" }

// IsMLX reports whether the MLX backend runs the manifest.
func (m *Manifest) IsMLX() bool { return m.Backend == "mlx" }

// mlxSubfolders are the parts every mflux model folder has, in the
// diffusers layout mflux-save also writes; each holds safetensors files.
var mlxSubfolders = []string{"transformer", "text_encoder", "vae"}

// checkMLXFolder reports what keeps mflux from loading a model folder.
func checkMLXFolder(dir string) string {
	var missing []string
	for _, sub := range mlxSubfolders {
		if !hasSafetensors(filepath.Join(dir, sub)) {
			missing = append(missing, sub+"/")
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("%s isn't a complete mflux model folder: no .safetensors files in %s. mflux loads the diffusers layout (transformer/, text_encoder/, vae/, each with its safetensors) that mflux-save writes and Hugging Face repos have",
		filepath.Base(dir), strings.Join(missing, ", "))
}

// hasSafetensors reports whether dir holds a .safetensors file (not a
// macOS "._" metadata file, which mflux skips too).
func hasSafetensors(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".safetensors") && !strings.HasPrefix(e.Name(), "._") {
			return true
		}
	}
	return false
}

// checkMLX checks what the MLX backend needs: one of its architectures,
// a model folder or an mflux model name, and no passes it can't run.
func checkMLX(is *Issues, m *Manifest) {
	if !slices.Contains(MLXArchitectures, m.Architecture) {
		is.add(Error, "/backend", "the MLX backend runs %s, not %s", strings.Join(MLXArchitectures, ", "), m.Architecture)
	}
	c := m.Components
	name := ""
	if m.EngineOptions != nil {
		name = m.EngineOptions.MLXModel
		if q := m.EngineOptions.Quantize; q != 0 && !slices.Contains([]int{3, 4, 5, 6, 8}, q) {
			is.add(Error, "/engine_options/quantize", "quantize is 3, 4, 5, 6 or 8 bits, got %d", q)
		}
	}
	if c.Model == nil && c.DiffusionModel == nil && name == "" {
		is.add(Error, "/components", "needs a model folder in components.model, or engine_options.mlx_model naming the model")
	}
	if strings.HasPrefix(m.Architecture, "qwen-image") && name == "" && (c.Model != nil || c.DiffusionModel != nil) {
		is.add(Warning, "/engine_options/mlx_model", "a Qwen Image folder loads as Qwen Image 2512 unless mlx_model names its version; set it to qwen-image-2.1 for a 2.1 folder (or qwen-image-edit-2511 for Edit 2511)")
	}
	if len(c.VAE.Items) > 0 || len(c.TextEncoders) > 0 {
		is.add(Warning, "/components", "the MLX backend loads the text encoders and VAE from the model folder; the separate files are ignored")
	}
	if len(m.Stages) > 0 {
		is.add(Error, "/stages", "the MLX backend doesn't run stages")
	}
	for i := range m.Detailers {
		is.add(Error, fmt.Sprintf("/detailers/%d", i), "detailers run on stable-diffusion.cpp only")
	}
	for k := range m.Fixed {
		if strings.HasPrefix(k, "hires") || k == "sigmas" {
			is.add(Warning, "/fixed/"+k, "the MLX backend ignores %s", k)
		}
	}
}
