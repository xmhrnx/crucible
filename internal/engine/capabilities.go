package engine

import "slices"

// Mode is how an image input feeds jobs.
type Mode string

// Image input modes.
const (
	ModeSingle   Mode = "single"
	ModeBatch    Mode = "batch"
	ModeMultiRef Mode = "multi_ref"
)

// Capability describes what one architecture supports. It is the table
// docs/capabilities.md documents; the validator and the manifest wizard
// read it.
type Capability struct {
	NativeOnly      bool // requires the stable-diffusion.cpp backend
	Audio           bool // produces a synchronized stereo soundtrack
	Video           bool // produces one video per job
	Key             string
	Label           string
	Tasks           []string
	SingleFile      bool     // accepts an all-in-one checkpoint in components.model
	TextEncoders    []string // roles, in the order the wizard shows them
	RequiredRoles   []string // roles that must be present when SingleFile isn't used
	Binds           []string // valid bind targets
	Modes           []Mode
	MaxRefs         int
	VAECount        int // how many VAE files the architecture can take
	ShardedWeights  bool
	MidRunCancel    bool
	LoRAHotSwap     bool
	DefaultSize     string
	DefaultSteps    int
	DefaultCFG      float64
	DefaultSampler  string
	UsesGuidance    bool // distilled guidance instead of CFG
	HeaderSignature []string
	// Fixed are per-job values the template forces (distilled models).
	Fixed map[string]any
	// MultipleOf is the size granularity in pixels.
	MultipleOf int
	// SizeOptions are the template's size choices.
	SizeOptions []string
	// PromptHelp is the template's help text for the prompt.
	PromptHelp string
	// MatchInputPixels is the pixel count "match_input" scales the first
	// input image to (keeping its aspect); 0 only shrinks to 1600×1600.
	MatchInputPixels int
	// RefShortSide shrinks reference images whose short side is longer
	// before they reach the engine; 0 passes them as they are.
	RefShortSide int
	// VAE3D marks a VAE built from 3-D convolutions; on Apple GPUs it runs
	// on the CPU (see the sdcpp backend).
	VAE3D bool
	// VAETilesItself marks a VAE that always works in tiles with its own
	// overlap (MiniMax H3's, 256 px with 25%); the vae_tiling option would
	// only raise the overlap to 50% and redo each pixel about four times.
	VAETilesItself bool
	// RecommendedRNG is the noise RNG the model's docs use.
	RecommendedRNG string
	// SDCpp reports whether the pinned stable-diffusion.cpp can run it.
	SDCpp bool
}

var commonBinds = []string{
	"prompt", "negative_prompt", "sample_steps", "cfg_scale", "sample_method", "scheduler",
	"width", "height", "seed", "batch_count", "strength", "eta", "init_image", "mask", "loras",
	"sigmas", "hires", "hires_upscaler", "hires_scale", "hires_steps", "hires_strength", "hires_sigmas",
}

func with(base []string, extra ...string) []string {
	out := append([]string{}, base...)
	return append(out, extra...)
}

var clipBinds = []string{"prompt", "negative_prompt", "sample_steps", "cfg_scale", "sample_method", "scheduler", "width", "height", "seed", "flow_shift", "video_frames", "fps", "loras"}
var videoBinds = with(clipBinds, "init_image")

var textImageBinds = []string{"prompt", "negative_prompt", "sample_steps", "cfg_scale", "sample_method", "scheduler", "width", "height", "seed", "batch_count", "flow_shift", "loras"}

var capabilities = []Capability{
	{
		Key: "sd1", SDCpp: true, Label: "Stable Diffusion 1.x", Tasks: []string{"generate", "edit", "inpaint"},
		SingleFile: true, TextEncoders: []string{"clip_l"}, RequiredRoles: []string{"clip_l"},
		Binds: with(commonBinds, "clip_skip"), Modes: []Mode{ModeSingle, ModeBatch}, VAECount: 1,
		DefaultSize: "512x512", DefaultSteps: 25, DefaultCFG: 7, DefaultSampler: "euler_a",
		MidRunCancel: false, LoRAHotSwap: false,
		HeaderSignature: []string{"model.diffusion_model.input_blocks", "cond_stage_model"},
	},
	{
		Key: "sdxl", SDCpp: true, Label: "Stable Diffusion XL", Tasks: []string{"generate", "edit", "inpaint"},
		SingleFile: true, TextEncoders: []string{"clip_l", "clip_g"}, RequiredRoles: []string{"clip_l", "clip_g"},
		Binds: with(commonBinds, "clip_skip"), Modes: []Mode{ModeSingle, ModeBatch}, VAECount: 1,
		DefaultSize: "1024x1024", DefaultSteps: 30, DefaultCFG: 6, DefaultSampler: "dpm++2m",
		HeaderSignature: []string{"conditioner.embedders.1", "model.diffusion_model.label_emb"},
	},
	{
		Key: "sd3", SDCpp: true, Label: "Stable Diffusion 3.x", Tasks: []string{"generate", "edit"},
		TextEncoders: []string{"clip_l", "clip_g", "t5xxl"}, RequiredRoles: []string{"clip_l", "clip_g", "t5xxl"},
		Binds: with(commonBinds, "flow_shift"), Modes: []Mode{ModeSingle, ModeBatch}, VAECount: 1,
		DefaultSize: "1024x1024", DefaultSteps: 28, DefaultCFG: 4.5, DefaultSampler: "euler",
		HeaderSignature: []string{"joint_blocks"},
	},
	{
		Key: "flux-dev", SDCpp: true, Label: "Flux.1 dev / schnell", Tasks: []string{"generate", "edit"},
		TextEncoders: []string{"clip_l", "t5xxl"}, RequiredRoles: []string{"clip_l", "t5xxl"},
		Binds: with(commonBinds, "guidance", "flow_shift"), Modes: []Mode{ModeSingle, ModeBatch}, VAECount: 1,
		DefaultSize: "1024x1024", DefaultSteps: 20, DefaultCFG: 1, DefaultSampler: "euler", UsesGuidance: true,
		HeaderSignature: []string{"double_blocks", "single_blocks"},
	},
	{
		Key: "flux-kontext", SDCpp: true, Label: "Flux.1 Kontext", Tasks: []string{"edit"},
		TextEncoders: []string{"clip_l", "t5xxl"}, RequiredRoles: []string{"clip_l", "t5xxl"},
		Binds: with(commonBinds, "guidance", "flow_shift", "ref_images"), Modes: []Mode{ModeSingle, ModeBatch, ModeMultiRef},
		MaxRefs: 4, VAECount: 1, DefaultSize: "match_input", MatchInputPixels: 1024 * 1024, DefaultSteps: 20, DefaultCFG: 1, DefaultSampler: "euler",
		UsesGuidance: true, HeaderSignature: []string{"double_blocks", "single_blocks"},
	},
	{
		Key: "qwen-image", SDCpp: true, Label: "Qwen-Image", Tasks: []string{"generate"},
		TextEncoders: []string{"llm"}, RequiredRoles: []string{"llm"},
		Binds: with(commonBinds, "flow_shift"), Modes: []Mode{ModeSingle, ModeBatch}, VAECount: 1,
		DefaultSize: "1328x1328", DefaultSteps: 20, DefaultCFG: 2.5, DefaultSampler: "euler",
		HeaderSignature: []string{"transformer_blocks", "img_in"},
	},
	{
		Key: "qwen-image-edit", SDCpp: true, Label: "Qwen-Image-Edit", Tasks: []string{"edit"},
		TextEncoders: []string{"llm", "llm_vision"}, RequiredRoles: []string{"llm"},
		Binds: with(commonBinds, "flow_shift", "ref_images"), Modes: []Mode{ModeSingle, ModeBatch, ModeMultiRef},
		MaxRefs: 3, VAECount: 1, DefaultSize: "match_input", MatchInputPixels: 1024 * 1024, DefaultSteps: 20, DefaultCFG: 2.5, DefaultSampler: "euler",
		HeaderSignature: []string{"transformer_blocks", "img_in"},
	},
	{
		// MiniMax H3-Image: single-stream DiT, MiniMax-H3's Qwen3-VL-32B
		// text encoder, dedicated image VAE, distilled to 6 steps at CFG 1
		// (no negative prompt), edges on multiples of 32, up to 16
		// references addressed as <Picture N>. sd.cpp runs it with
		// --sigmas minimax-h3-image; it has no prompt expansion.
		Key: "minimax-h3-image", Label: "MiniMax H3 Image", SDCpp: true, Tasks: []string{"generate", "edit"},
		// llm_vision: the Qwen3-VL vision tower (an mmproj GGUF) when it
		// isn't inside the llm file; reference-image editing needs it.
		TextEncoders: []string{"llm", "llm_vision"}, RequiredRoles: []string{"llm"},
		Binds: []string{"prompt", "sample_steps", "cfg_scale", "sample_method", "scheduler", "width", "height", "seed", "batch_count", "ref_images", "loras"},
		Modes: []Mode{ModeSingle, ModeBatch, ModeMultiRef}, MaxRefs: 16, VAECount: 1,
		DefaultSize: "2048x2048", MatchInputPixels: 2048 * 2048, RefShortSide: 1024, VAE3D: true, VAETilesItself: true, DefaultSteps: 6, DefaultCFG: 1, DefaultSampler: "euler", MultipleOf: 32,
		Fixed: map[string]any{"sample_steps": 6, "cfg_scale": 1, "sample_method": "euler", "scheduler": "minimax-h3-image"},
		SizeOptions: []string{"match_input", "1024x1024", "2048x2048", "2368x1760", "1760x2368", "2720x1536", "1536x2720",
			"4096x4096", "4736x3552", "3552x4736", "5472x3072", "3072x5472"},
		RecommendedRNG: "cpu",
		PromptHelp:     "Refer to reference images as <Picture 1>, <Picture 2>… in the order they were added.",
	},
	{
		Key: "z-image", Label: "Z-Image", SDCpp: true, NativeOnly: true, Tasks: []string{"generate"},
		TextEncoders: []string{"llm"}, RequiredRoles: []string{"llm"}, VAECount: 1,
		Binds: textImageBinds, DefaultSize: "1024x1024", DefaultSteps: 20, DefaultCFG: 5, DefaultSampler: "euler",
	},
	{
		Key: "z-image-turbo", Label: "Z-Image Turbo", SDCpp: true, NativeOnly: true, Tasks: []string{"generate"},
		TextEncoders: []string{"llm"}, RequiredRoles: []string{"llm"}, VAECount: 1,
		Binds: textImageBinds, DefaultSize: "1024x1024", DefaultSteps: 8, DefaultCFG: 1, DefaultSampler: "euler",
		Fixed: map[string]any{"cfg_scale": 1, "sample_steps": 8},
	},
	{
		Key: "chroma", Label: "Chroma", SDCpp: true, NativeOnly: true, Tasks: []string{"generate"},
		TextEncoders: []string{"t5xxl"}, RequiredRoles: []string{"t5xxl"}, VAECount: 1,
		Binds: textImageBinds, DefaultSize: "1024x1024", DefaultSteps: 20, DefaultCFG: 4, DefaultSampler: "euler",
	},
	h3Capability(false),
	h3Capability(true),
	{
		Key: "hunyuan-video-1.5", Label: "HunyuanVideo 1.5", SDCpp: true, NativeOnly: true, Video: true, VAE3D: true,
		Tasks:        []string{"txt2vid", "img2vid"},
		TextEncoders: []string{"llm", "t5xxl"}, RequiredRoles: []string{"llm", "t5xxl"}, VAECount: 1,
		Binds: videoBinds, Modes: []Mode{ModeSingle, ModeBatch},
		MultipleOf: 16, DefaultSize: "1280x720", SizeOptions: []string{"1280x720", "720x1280", "848x480", "480x848"},
		DefaultSteps: 20, DefaultCFG: 6, DefaultSampler: "euler",
		PromptHelp: "Use a T2V checkpoint for text alone or an I2V checkpoint with a starting frame.",
	},
	{
		Key: "wan", NativeOnly: true, Label: "Wan 2.1 / 2.2 TI2V", SDCpp: true, Video: true, VAE3D: true,
		Tasks:        []string{"txt2vid", "img2vid"},
		TextEncoders: []string{"t5xxl", "clip_vision"}, RequiredRoles: []string{"t5xxl"},
		Binds: videoBinds,
		Modes: []Mode{ModeSingle, ModeBatch}, VAECount: 1,
		DefaultSize: "832x480", SizeOptions: []string{"832x480", "480x832", "1280x704", "704x1280"},
		MultipleOf: 32, DefaultSteps: 30, DefaultCFG: 6, DefaultSampler: "euler",
	},
}

// Capabilities lists every supported architecture in display order.
func Capabilities() []Capability { return capabilities }

// Lookup returns the capability for an architecture key.
func Lookup(key string) (Capability, bool) {
	for _, c := range capabilities {
		if c.Key == key {
			return c, true
		}
	}
	return Capability{}, false
}

// HasBind reports whether the architecture accepts a bind target.
func (c Capability) HasBind(name string) bool {
	if _, _, _, ok := PassBind(name); ok && !c.Video {
		return true
	}
	return contains(c.Binds, name)
}

// HasRole reports whether the architecture takes a text encoder role.
func (c Capability) HasRole(role string) bool { return contains(c.TextEncoders, role) }

// HasMode reports whether the architecture supports an image mode.
func (c Capability) HasMode(m Mode) bool {
	return slices.Contains(c.Modes, m)
}

func contains(list []string, s string) bool {
	return slices.Contains(list, s)
}
