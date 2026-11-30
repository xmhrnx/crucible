package engine

import "time"

// LoRA is one resolved LoRA in a job.
type LoRA struct {
	ID       string  `json:"id,omitempty"`
	Path     string  `json:"path"`
	Strength float64 `json:"strength"`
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
	BatchCount     int      `json:"batch_count"`
	Strength       float64  `json:"strength,omitempty"`
	ClipSkip       int      `json:"clip_skip,omitempty"`
	Eta            float64  `json:"eta,omitempty"`
	FlowShift      float64  `json:"flow_shift,omitempty"`
	InitImage      string   `json:"init_image,omitempty"`
	RefImages      []string `json:"ref_images,omitempty"`
	Mask           string   `json:"mask,omitempty"`
	LoRAs          []LoRA   `json:"loras,omitempty"`
}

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
