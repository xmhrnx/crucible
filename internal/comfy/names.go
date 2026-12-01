package comfy

import (
	"strings"

	"crucible/internal/engine"
)

// samplers maps ComfyUI's sampler names to stable-diffusion.cpp's, the
// reverse of the PyTorch worker's table (pyworker/crucible_torch/names.py).
var samplers = map[string]string{
	"euler": "euler", "euler_ancestral": "euler_a", "euler_cfg_pp": "euler_cfg_pp",
	"euler_ancestral_cfg_pp": "euler_a_cfg_pp", "gradient_estimation": "euler_ge", "heun": "heun",
	"dpm_2": "dpm2", "dpmpp_2s_ancestral": "dpm++2s_a", "dpmpp_2m": "dpm++2m",
	"dpmpp_2m_sde": "dpm++2m_sde_bt", "dpmpp_2m_sde_gpu": "dpm++2m_sde", "er_sde": "er_sde",
	"res_multistep": "res_multistep", "ipndm": "ipndm", "ipndm_v": "ipndm_v", "lms": "lms",
	"lcm": "lcm", "ddim": "ddim_trailing",
}

// nearSamplers stand in on stable-diffusion.cpp for ComfyUI samplers it
// lacks.
var nearSamplers = map[string]string{
	"dpmpp_sde": "dpm++2m_sde", "dpmpp_sde_gpu": "dpm++2m_sde", "dpmpp_2m_sde_heun": "dpm++2m_sde",
	"dpmpp_2m_sde_heun_gpu": "dpm++2m_sde", "dpmpp_3m_sde": "dpm++2m_sde", "dpmpp_3m_sde_gpu": "dpm++2m_sde",
	"dpm_2_ancestral": "dpm2", "heunpp2": "heun", "uni_pc": "dpm++2m", "uni_pc_bh2": "dpm++2m",
	"deis": "dpm++2m", "res_multistep_ancestral": "res_multistep", "seeds_2": "res_2s", "seeds_3": "res_2s",
	"sa_solver": "er_sde", "sa_solver_pece": "er_sde", "ddpm": "euler_a", "dpm_fast": "dpm++2m",
	"dpm_adaptive": "dpm++2m",
}

var schedulers = map[string]string{
	"normal": "discrete", "karras": "karras", "exponential": "exponential", "sgm_uniform": "sgm_uniform",
	"simple": "simple", "beta": "beta", "kl_optimal": "kl_optimal",
}

var nearSchedulers = map[string]string{"ddim_uniform": "discrete", "linear_quadratic": "simple", "align_your_steps": "ays"}

// sampler returns the manifest's sampler name for a ComfyUI one, and a
// note when it had to pick a near equivalent.
func sampler(name, backend string) (string, string) {
	if v, ok := samplers[name]; ok {
		return v, ""
	}
	if backend == "torch" && contains(engine.TorchSamplers, name) {
		return name, ""
	}
	if v, ok := nearSamplers[name]; ok {
		return v, "stable-diffusion.cpp has no " + name + " sampler; using " + v
	}
	return "euler", "unknown sampler " + name + "; using euler"
}

func scheduler(name, backend string) (string, string) {
	if v, ok := schedulers[name]; ok {
		return v, ""
	}
	if backend == "torch" && contains(engine.TorchSchedulers, name) {
		return name, ""
	}
	if v, ok := nearSchedulers[name]; ok {
		return v, "stable-diffusion.cpp has no " + name + " scheduler; using " + v
	}
	return "default", "unknown scheduler " + name + "; using the model's default"
}

// latentUpscalers maps ComfyUI's latent upscale methods to the highres
// pass's.
var latentUpscalers = map[string]string{
	"nearest-exact": "latent_nearest_exact", "bilinear": "latent", "area": "latent_antialiased",
	"bicubic": "latent_bicubic", "bislerp": "latent",
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// slug makes a manifest id.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" {
		return "workflow"
	}
	return out
}
