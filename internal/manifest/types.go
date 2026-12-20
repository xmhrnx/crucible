// Package manifest reads, writes, resolves and validates model manifests
// (see docs/manifest.md). It has no UI or engine dependencies beyond the
// capability table.
package manifest

import (
	"strings"

	"crucible/internal/engine"
)

// SchemaVersion is the manifest format version this build reads.
const SchemaVersion = 1

// Manifest is one model manifest file.
type Manifest struct {
	SchemaRef     string          `json:"$schema,omitempty"`
	SchemaVersion int             `json:"schema_version"`
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description,omitempty"`
	Architecture  string          `json:"architecture"`
	Backend       string          `json:"backend,omitempty"`
	Tasks         []string        `json:"tasks"`
	Components    Components      `json:"components"`
	EngineOptions *engine.Options `json:"engine_options,omitempty"`
	Fixed         map[string]any  `json:"fixed,omitempty"`
	// Stages split sampling into parts with their own CFG and sampler.
	Stages []engine.Stage `json:"stages,omitempty"`
	// Detailers repaint detected objects after generation.
	Detailers []Detailer `json:"detailers,omitempty"`
	Inputs    []Input    `json:"inputs"`
	Presets   []Preset   `json:"presets,omitempty"`
	Output    *Output    `json:"output,omitempty"`
}

// Components lists the model's files.
type Components struct {
	Model          *Component    `json:"model,omitempty"`
	DiffusionModel *Component    `json:"diffusion_model,omitempty"`
	VAE            ComponentList `json:"vae,omitzero"`
	TextEncoders   []TextEncoder `json:"text_encoders,omitempty"`
	AudioVAE       *Component    `json:"audio_vae,omitempty"`
	PreviewDecoder *Component    `json:"preview_decoder,omitempty"`
	// Upscaler is an image upscaler model (ESRGAN and the like) for the
	// highres pass.
	Upscaler *Component `json:"upscaler,omitempty"`
	// Detectors are YOLOv8 detection models the detailers use.
	Detectors []Detector `json:"detectors,omitempty"`
	LoRAs     []LoRA     `json:"loras,omitempty"`
}

// Component is one model file, or a set of shards.
type Component struct {
	Path       PathSpec            `json:"path,omitzero"`
	Download   *Download           `json:"download,omitempty"`
	Variants   map[string]*Variant `json:"variants,omitempty"`
	Optional   bool                `json:"optional,omitempty"`
	WeightType string              `json:"weight_type,omitempty"`
	Notes      string              `json:"notes,omitempty"`
}

// TextEncoder is a component with a role from the capability table.
type TextEncoder struct {
	Role       string              `json:"role"`
	Path       PathSpec            `json:"path,omitzero"`
	Download   *Download           `json:"download,omitempty"`
	Variants   map[string]*Variant `json:"variants,omitempty"`
	Optional   bool                `json:"optional,omitempty"`
	WeightType string              `json:"weight_type,omitempty"`
	Notes      string              `json:"notes,omitempty"`
}

// LoRA is a LoRA shipped with the manifest.
type LoRA struct {
	ID              string    `json:"id"`
	Name            string    `json:"name,omitempty"`
	Path            string    `json:"path,omitempty"`
	Download        *Download `json:"download,omitempty"`
	DefaultStrength *float64  `json:"default_strength,omitempty"`
	// ClipStrength is the strength on the text encoder, when it differs
	// from the model strength (ComfyUI's strength_clip).
	ClipStrength     *float64 `json:"clip_strength,omitempty"`
	EnabledByDefault bool     `json:"enabled_by_default,omitempty"`
	TriggerWords     []string `json:"trigger_words,omitempty"`
	Notes            string   `json:"notes,omitempty"`
}

// Strength returns the default strength, 1 when unset.
func (l LoRA) Strength() float64 {
	if l.DefaultStrength == nil {
		return 1
	}
	return *l.DefaultStrength
}

// Input types.
const (
	TypeInt       = "int"
	TypeFloat     = "float"
	TypeBool      = "bool"
	TypeText      = "text"
	TypeEnum      = "enum"
	TypeSeed      = "seed"
	TypeSize      = "size"
	TypeAudio     = "audio"
	TypeVideo     = "video"
	TypeImage     = "image"
	TypeMask      = "mask"
	TypeLoRAStack = "lora_stack"
)

// InputTypes lists every input type in the order the editor offers them.
var InputTypes = []string{TypeText, TypeInt, TypeFloat, TypeBool, TypeEnum, TypeSeed, TypeSize, TypeImage, TypeAudio, TypeVideo, TypeMask, TypeLoRAStack}

// Input is one field of the run form.
type Input struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Bind        Bind           `json:"bind"`
	Label       string         `json:"label,omitempty"`
	Help        string         `json:"help,omitempty"`
	Group       string         `json:"group,omitempty"`
	Advanced    bool           `json:"advanced,omitempty"`
	VisibleIf   map[string]any `json:"visible_if,omitempty"`
	Required    bool           `json:"required,omitempty"`
	Optional    bool           `json:"optional,omitempty"`
	Default     any            `json:"default,omitempty"`
	Min         *float64       `json:"min,omitempty"`
	Max         *float64       `json:"max,omitempty"`
	Step        float64        `json:"step,omitempty"`
	Multiline   bool           `json:"multiline,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
	Options     []EnumOption   `json:"options,omitempty"`
	SeedModes   []string       `json:"seed_modes,omitempty"`
	MultipleOf  int            `json:"multiple_of,omitempty"`
	Modes       []engine.Mode  `json:"modes,omitempty"`
	DefaultMode engine.Mode    `json:"default_mode,omitempty"`
	MaxRefs     int            `json:"max_refs,omitempty"`
	For         string         `json:"for,omitempty"`

	AllowManifestLoRAs *bool         `json:"allow_manifest_loras,omitempty"`
	AllowExternal      bool          `json:"allow_external,omitempty"`
	StrengthRange      *NumericRange `json:"strength,omitempty"`
}

// NumericRange is a slider range.
type NumericRange struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Step float64 `json:"step,omitempty"`
}

// Preset is a named set of input values.
type Preset struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Values      map[string]any `json:"values"`
}

// Output says where results go.
type Output struct {
	Folder           string `json:"folder,omitempty"`
	FilenameTemplate string `json:"filename_template,omitempty"`
	// KeepAlpha gives outputs the transparency of the init image, as
	// ComfyUI's split/join alpha nodes do around img2img.
	KeepAlpha bool `json:"keep_alpha,omitempty"`
}

// DefaultFilenameTemplate is used when a manifest sets none.
const DefaultFilenameTemplate = "{date}/{manifest}_{input_name}_{seed}_{index}.png"

// LoRALimit is how many LoRAs a lora_stack input allows (its "max").
func (in Input) LoRALimit() int {
	if in.Max == nil || *in.Max < 1 {
		return 8
	}
	return int(*in.Max)
}

// AllowsManifestLoRAs reports allow_manifest_loras, true by default.
func (in Input) AllowsManifestLoRAs() bool {
	return in.AllowManifestLoRAs == nil || *in.AllowManifestLoRAs
}

// DisplayLabel is the label, or the id made readable.
func (in Input) DisplayLabel() string {
	if in.Label != "" {
		return in.Label
	}
	s := strings.ReplaceAll(in.ID, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
