package engine

import "time"

// LoRA is one resolved LoRA in a job.
type LoRA struct {
	ID       string  `json:"id,omitempty"`
	Path     string  `json:"path"`
	Strength float64 `json:"strength"`
	// ClipStrength is the strength on the text encoder, when it differs
	// from Strength (ComfyUI's strength_clip).
	ClipStrength *float64 `json:"clip_strength,omitempty"`
}

// Params are the resolved per-job engine parameters: every bind target has
// a field here. The worker hands them to the backend unchanged.
type Params struct {
	Prompt         string   `json:"prompt"`
	NegativePrompt string   `json:"negative_prompt,omitempty"`
	SampleSteps    int      `json:"sample_steps"`
	CFGScale       float64  `json:"cfg_scale"`
	ImgCFGScale    float64  `json:"img_cfg_scale,omitempty"`
	Guidance       float64  `json:"guidance,omitempty"`
	SampleMethod   string   `json:"sample_method"`
	Scheduler      string   `json:"scheduler,omitempty"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	Seed           int64    `json:"seed"`
	VideoFrames    int      `json:"video_frames,omitempty"`
	FPS            int      `json:"fps,omitempty"`
	BatchCount     int      `json:"batch_count"`
	Strength       float64  `json:"strength,omitempty"`
	ClipSkip       int      `json:"clip_skip,omitempty"`
	Eta            float64  `json:"eta,omitempty"`
	FlowShift      float64  `json:"flow_shift,omitempty"`
	InitImage      string   `json:"init_image,omitempty"`
	EndImage       string   `json:"end_image,omitempty"`
	RefVideos      []string `json:"ref_videos,omitempty"`
	RefVideoAudio  []string `json:"ref_video_audio,omitempty"`
	RefAudios      []string `json:"ref_audios,omitempty"`
	RefImages      []string `json:"ref_images,omitempty"`
	Mask           string   `json:"mask,omitempty"`
	LoRAs          []LoRA   `json:"loras,omitempty"`
	// Sigmas replaces the scheduler's schedule: descending noise levels,
	// one more than the steps.
	Sigmas []float64 `json:"sigmas,omitempty"`
	// Hires is a second pass at a larger size; nil or disabled skips it.
	Hires *Hires `json:"hires,omitempty"`
	// Stages split the sampling into consecutive parts of one schedule,
	// each with its own CFG and sampler (ComfyUI's KSamplerAdvanced
	// start/end steps).
	Stages []Stage `json:"stages,omitempty"`
	// Detailers repaint detected objects (faces, hands …) one after
	// another on the finished image.
	Detailers []Detailer `json:"detailers,omitempty"`
}

// Hires is the highres-fix pass: the first image is upscaled (in latent
// space, by resampling, or with an upscaler model) and refined with the
// same model and prompt.
type Hires struct {
	Enabled bool `json:"enabled"`
	// Upscaler is latent, latent_nearest, latent_nearest_exact,
	// latent_antialiased, latent_bicubic, latent_bicubic_antialiased,
	// lanczos, nearest, model or none.
	Upscaler  string    `json:"upscaler,omitempty"`
	ModelPath string    `json:"model_path,omitempty"`
	Scale     float64   `json:"scale,omitempty"`
	Steps     int       `json:"steps,omitempty"`
	Strength  float64   `json:"strength,omitempty"`
	Sigmas    []float64 `json:"sigmas,omitempty"`
}

// HiresUpscalers are the valid Hires.Upscaler values.
var HiresUpscalers = []string{"latent", "latent_nearest", "latent_nearest_exact", "latent_antialiased", "latent_bicubic",
	"latent_bicubic_antialiased", "lanczos", "nearest", "model", "none"}

// Timings is the time spent in each phase of a job.
type Timings struct {
	Load       time.Duration   `json:"load"`
	TextEncode time.Duration   `json:"text_encode"`
	Steps      []time.Duration `json:"steps"`
	VAEDecode  time.Duration   `json:"vae_decode"`
	Total      time.Duration   `json:"total"`
	PeakMemory uint64          `json:"peak_memory"`
}

// Phase names reported in progress events.
const (
	PhaseLoad   = "load"
	PhaseEncode = "encode"
	PhaseSample = "sample"
	PhaseDecode = "decode"
)
