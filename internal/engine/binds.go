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
	{"batch_count", []string{"int"}, "Images per job."},
	{"strength", []string{"float"}, "Denoising strength for img2img."},
	{"clip_skip", []string{"int"}, "CLIP layers to skip."},
	{"eta", []string{"float"}, "Ancestral noise."},
	{"flow_shift", []string{"float"}, "Flow-matching timestep shift."},
	{"init_image", []string{"image"}, "Image to start from."},
	{"ref_images", []string{"image"}, "Reference images."},
	{"mask", []string{"mask"}, "Inpainting mask."},
	{"loras", []string{"lora_stack"}, "LoRAs and strengths."},
}

// Samplers are the sample_method values the engine accepts.
var Samplers = []string{"euler", "euler_a", "heun", "dpm2", "dpm++2s_a", "dpm++2m", "dpm++2mv2", "ipndm", "ipndm_v", "lcm", "ddim_trailing", "tcd"}

// Schedulers are the scheduler values the engine accepts.
var Schedulers = []string{"default", "discrete", "karras", "exponential", "ays", "gits", "simple", "smoothstep",
	// sigma presets: the sdcpp backend expands them to fixed schedules
	"minimax-h3-image", "p-h3-image", "qwen-image-2.1-turbo", "hyperflow-h3-flash-4", "hyperflow-h3-flash-6", "hyperflow-h3-flash-8"}

// LookupBind finds a bind target by name.
func LookupBind(name string) (BindInfo, bool) {
	for _, b := range Binds {
		if b.Name == name {
			return b, true
		}
	}
	return BindInfo{}, false
}
