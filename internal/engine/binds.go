package engine

// BindInfo describes one engine parameter a manifest input may bind to.
type BindInfo struct {
	Name  string
	Types []string // input types that may bind it
	Help  string
}

// Binds is the fixed set of engine parameters. Manifests choose which to
// expose; they can't add to it.
var Binds = []BindInfo{
	{"prompt", []string{"text"}, "The prompt or edit instruction."},
	{"negative_prompt", []string{"text"}, "What to steer away from."},
	{"sample_steps", []string{"int"}, "Number of sampling steps."},
	{"cfg_scale", []string{"float"}, "Classifier-free guidance scale."},
	{"img_cfg_scale", []string{"float"}, "Image guidance for instruction-edit models."},
	{"guidance", []string{"float"}, "Distilled guidance."},
	{"sample_method", []string{"enum"}, "Sampler."},
	{"scheduler", []string{"enum"}, "Noise schedule."},
	{"width", []string{"size"}, "Output width."},
	{"height", []string{"size"}, "Output height."},
	{"seed", []string{"seed"}, "Noise seed."},
	{"video_frames", []string{"int"}, "Frames per video (4n + 1 for Wan)."},
	{"fps", []string{"int"}, "Video frames per second."},
	{"batch_count", []string{"int"}, "Images per job."},
	{"strength", []string{"float"}, "Denoising strength for img2img."},
	{"clip_skip", []string{"int"}, "CLIP layers to skip."},
	{"eta", []string{"float"}, "Ancestral noise."},
	{"flow_shift", []string{"float"}, "Flow-matching timestep shift."},
	{"init_image", []string{"image"}, "Image to start from."},
	{"end_image", []string{"image"}, "Final keyframe."},
	{"ref_videos", []string{"video"}, "Video references, including their soundtracks."},
	{"ref_video_audio", []string{"audio"}, "Replacement soundtracks in reference video order."},
	{"ref_audios", []string{"audio"}, "Independent audio references."},
	{"ref_images", []string{"image"}, "Reference images."},
	{"mask", []string{"mask"}, "Inpainting mask."},
	{"loras", []string{"lora_stack"}, "LoRAs and strengths."},
	{"sigmas", []string{"text"}, "Explicit noise schedule: descending values ending in 0, or a preset name."},
	{"hires", []string{"bool"}, "Run the highres-fix second pass."},
	{"hires_upscaler", []string{"enum"}, "How the highres pass upscales: latent, lanczos, model, …"},
	{"hires_scale", []string{"float"}, "Highres pass size, as a multiple of the first."},
	{"hires_steps", []string{"int"}, "Highres pass steps; 0 uses the first pass's."},
	{"hires_strength", []string{"float"}, "Highres pass denoising strength."},
	{"hires_sigmas", []string{"text"}, "Explicit noise schedule for the highres pass."},
}

// Samplers are the sample_method values the engine accepts (the pinned
// stable-diffusion.cpp's list). The PyTorch backend maps each to ComfyUI's
// sampler of the same method.
var Samplers = []string{
	"euler", "euler_a", "euler_cfg_pp", "euler_a_cfg_pp", "euler_ge", "heun", "dpm2", "dpm++2s_a",
	"dpm++2m", "dpm++2mv2", "dpm++2m_sde", "dpm++2m_sde_bt", "er_sde", "res_multistep", "res_2s",
	"ipndm", "ipndm_v", "lms", "lcm", "ddim_trailing", "tcd",
}

// TorchSamplers are ComfyUI samplers stable-diffusion.cpp lacks, valid in
// PyTorch manifests only.
var TorchSamplers = []string{
	"heunpp2", "exp_heun_2_x0", "exp_heun_2_x0_sde", "dpm_2_ancestral", "dpm_fast", "dpm_adaptive",
	"dpmpp_2s_ancestral_cfg_pp", "dpmpp_sde", "dpmpp_sde_gpu", "dpmpp_2m_cfg_pp", "dpmpp_2m_sde_heun",
	"dpmpp_2m_sde_heun_gpu", "dpmpp_3m_sde", "dpmpp_3m_sde_gpu", "ddpm", "deis", "cfgpp_ud10_ab",
	"res_multistep_cfg_pp", "res_multistep_ancestral", "res_multistep_ancestral_cfg_pp",
	"gradient_estimation_cfg_pp", "seeds_2", "seeds_3", "sa_solver", "sa_solver_pece", "uni_pc", "uni_pc_bh2",
}

// Schedulers includes every stable-diffusion.cpp scheduler. "default"
// leaves the model's own schedule in place.
var Schedulers = []string{"default", "discrete", "karras", "exponential", "ays", "gits", "sgm_uniform", "simple",
	"smoothstep", "kl_optimal", "beta", "lcm", "bong_tangent", "logit_normal", "flux", "flux2", "ltx2", "llada_image",
	// sigma presets: the sdcpp backend expands them to fixed schedules
	"minimax-h3-image", "p-h3-image", "qwen-image-2.1-turbo", "hyperflow-h3-flash-4", "hyperflow-h3-flash-6", "hyperflow-h3-flash-8"}

// TorchSchedulers are ComfyUI schedulers stable-diffusion.cpp lacks, valid
// in PyTorch manifests only.
var TorchSchedulers = []string{"ddim_uniform", "linear_quadratic"}

// LookupBind finds a bind target by name.
func LookupBind(name string) (BindInfo, bool) {
	if info, ok := lookupPassBind(name); ok {
		return info, true
	}
	for _, b := range Binds {
		if b.Name == name {
			return b, true
		}
	}
	return BindInfo{}, false
}
