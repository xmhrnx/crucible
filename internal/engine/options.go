package engine

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// Options are load-time engine options (manifest "engine_options").
type Options struct {
	FlashAttention       bool    `json:"flash_attention,omitempty"`
	VAETiling            bool    `json:"vae_tiling,omitempty"`
	OffloadParamsToCPU   bool    `json:"offload_params_to_cpu,omitempty"`
	KeepTextEncoderOnCPU bool    `json:"keep_text_encoder_on_cpu,omitempty"`
	KeepVAEOnCPU         bool    `json:"keep_vae_on_cpu,omitempty"`
	WeightType           string  `json:"weight_type,omitempty"`
	Threads              Threads `json:"threads,omitzero"`
	RNG                  string  `json:"rng,omitempty"`
	// ModelArgs is passed to stable-diffusion.cpp as is (its --model-args),
	// e.g. "qwen_image_zero_cond_t=true" for Qwen Image Edit 2511.
	ModelArgs string `json:"model_args,omitempty"`
	// MaxVRAM is stable-diffusion.cpp's --max-vram: a GiB budget, "0" for
	// the device's free memory, or a negative number to reserve that many
	// GiB. Unset uses the device's own budget (on Apple GPUs, Metal's
	// recommended working set).
	MaxVRAM string `json:"max_vram,omitempty"`
	// DisableSegmentedCompute runs each model in one piece instead of
	// streaming weights in segments when it looks too big for the budget.
	DisableSegmentedCompute bool `json:"disable_segmented_compute,omitempty"`
	// LoRAApplyMode is "auto", "immediately" (merge into the weights at
	// load) or "at_runtime" (extra work every step).
	LoRAApplyMode string `json:"lora_apply_mode,omitempty"`
	// ReferenceSize caps the short side of reference images in pixels;
	// 0 uses the architecture's default.
	ReferenceSize int `json:"reference_size,omitempty"`
	// MLXModel is the MLX backend's model: an mflux alias ("dev",
	// "schnell", "dev-kontext", "qwen-image", "qwen-image-2.1", …) or a
	// Hugging Face repo id that mflux downloads. With a model folder in
	// components it names the folder's family.
	MLXModel string `json:"mlx_model,omitempty"`
	// MLXBaseModel is the family of a third-party MLX repo or folder mflux
	// doesn't know by name ("dev", "qwen-image" …).
	MLXBaseModel string `json:"mlx_base_model,omitempty"`
	// Quantize has the MLX backend quantize the weights to this many bits
	// (3, 4, 5, 6 or 8) as it loads them; 0 keeps them as they are.
	Quantize int `json:"quantize,omitempty"`
}

// Threads is a thread count; 0 means "auto".
type Threads int

// MarshalJSON writes "auto" for 0.
func (t Threads) MarshalJSON() ([]byte, error) {
	if t <= 0 {
		return []byte(`"auto"`), nil
	}
	return []byte(strconv.Itoa(int(t))), nil
}

// UnmarshalJSON accepts "auto" or a positive integer.
func (t *Threads) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		if s != "auto" {
			return fmt.Errorf(`threads must be "auto" or a number, got %q`, s)
		}
		*t = 0
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*t = Threads(n)
	return nil
}

// IsZero lets omitempty-style encoders skip "auto".
func (t Threads) IsZero() bool { return t <= 0 }
