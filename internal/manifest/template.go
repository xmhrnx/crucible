package manifest

import (
	"maps"
	"strings"

	"crucible/internal/engine"
)

func f64(v float64) *float64 { return new(v) }

// Template returns a new manifest for an architecture with sensible
// inputs prefilled; component paths are left empty for the wizard.
func Template(arch string) *Manifest {
	caps, ok := engine.Lookup(arch)
	if !ok {
		return nil
	}
	m := &Manifest{
		SchemaVersion: SchemaVersion,
		ID:            arch + "-new",
		Name:          caps.Label,
		Architecture:  arch,
		Backend:       "sdcpp",
		Tasks:         append([]string{}, caps.Tasks...),
		EngineOptions: &engine.Options{FlashAttention: true, RNG: caps.RecommendedRNG},
	}
	if arch == "chroma" {
		m.EngineOptions.ModelArgs = "chroma_use_dit_mask=false"
	}
	if caps.SingleFile {
		m.Components.Model = &Component{Path: File("")}
	} else {
		m.Components.DiffusionModel = &Component{Path: File("")}
		m.Components.VAE = One(Component{Path: File("")})
		if caps.Audio {
			m.Components.AudioVAE = &Component{Path: File("")}
		}
		for _, r := range caps.RequiredRoles {
			m.Components.TextEncoders = append(m.Components.TextEncoders, TextEncoder{Role: r, Path: File("")})
		}
	}
	m.Inputs = TemplateInputs(caps)
	if len(caps.Fixed) > 0 {
		m.Fixed = map[string]any{}
		maps.Copy(m.Fixed, caps.Fixed)
	}
	return m
}

// TemplateInputs builds the default run form for an architecture: one
// input per useful bind target it accepts and doesn't fix.
func TemplateInputs(caps engine.Capability) []Input {
	var in []Input
	can := func(b string) bool { _, fixed := caps.Fixed[b]; return caps.HasBind(b) && !fixed }
	generates := containsStr(caps.Tasks, "generate") || caps.Video
	if can("ref_images") {
		modes := append([]engine.Mode{}, caps.Modes...)
		label := "Input image(s)"
		if generates {
			label = "Reference images (optional)"
		}
		in = append(in, Input{ID: "images", Type: TypeImage, Bind: Bind{"ref_images"}, Label: label,
			Modes: modes, DefaultMode: engine.ModeSingle, MaxRefs: caps.MaxRefs, Required: !generates})
	} else if can("init_image") {
		in = append(in, Input{ID: "init", Type: TypeImage, Bind: Bind{"init_image"}, Label: "Init image",
			Modes: []engine.Mode{engine.ModeSingle, engine.ModeBatch}, Optional: true})
		if can("mask") {
			in = append(in, Input{ID: "mask", Type: TypeMask, Bind: Bind{"mask"}, For: "init", Optional: true})
		}
	}
	if can("end_image") {
		in[0].Label = "First frame"
		in = append(in, Input{ID: "end", Type: TypeImage, Bind: Bind{"end_image"}, Label: "Last frame", Help: "Optional. Add a first frame to use this.", Modes: []engine.Mode{engine.ModeSingle}, DefaultMode: engine.ModeSingle, Optional: true})
	}
	if can("ref_videos") {
		in[0].DefaultMode = engine.ModeMultiRef
		media := func(id, typ, label, help string) Input {
			return Input{ID: id, Type: typ, Bind: Bind{id}, Label: label, Help: help, Optional: true, MaxRefs: caps.MaxRefs, Modes: []engine.Mode{engine.ModeMultiRef}, DefaultMode: engine.ModeMultiRef}
		}
		in = append(in, media("ref_videos", TypeVideo, "Reference videos", "Includes the original sound unless replaced below."),
			media("ref_video_audio", TypeAudio, "Replacement soundtracks", "The first track replaces the first video's audio, and so on."),
			media("ref_audios", TypeAudio, "Reference audio", "Independent voice, music or sound references."))
	}
	promptLabel := "Prompt"
	if !generates {
		promptLabel = "Instruction"
	}
	in = append(in, Input{ID: "prompt", Type: TypeText, Bind: Bind{"prompt"}, Label: promptLabel, Multiline: true,
		Placeholder: "Describe the image…", Help: caps.PromptHelp})
	if caps.Audio {
		in[len(in)-1].Placeholder = "Describe the scene, motion and soundtrack…"
		in = append(in, Input{ID: "video_frames", Type: TypeInt, Bind: Bind{"video_frames"}, Label: "Frames at 24 fps", Min: f64(5), Max: f64(158), Step: 17, Default: engine.H3Frames, Help: "5, 22, 39, 56, 73… frames. 56 frames give 2.33 seconds of video."},
			Input{ID: "flow_shift", Type: TypeFloat, Bind: Bind{"flow_shift"}, Label: "Flow shift", Min: f64(0.1), Max: f64(30), Step: 0.1, Default: 12, Advanced: true})
	} else if caps.Video {
		in[len(in)-1].Placeholder = "Describe the scene and motion…"
		in = append(in,
			Input{ID: "video_frames", Type: TypeInt, Bind: Bind{"video_frames"}, Label: "Frames", Min: f64(5), Max: f64(161), Step: 4, Default: engine.DefaultVideoFrames, Help: "Use 4n + 1 frames, e.g. 17, 33 or 81."},
			Input{ID: "fps", Type: TypeInt, Bind: Bind{"fps"}, Label: "Frames per second", Min: f64(1), Max: f64(60), Default: engine.DefaultFPS})
	}
	if can("negative_prompt") {
		in = append(in, Input{ID: "negative", Type: TypeText, Bind: Bind{"negative_prompt"}, Label: "Negative prompt", Multiline: true, Advanced: true})
	}
	if can("sample_steps") {
		in = append(in, Input{ID: "steps", Type: TypeInt, Bind: Bind{"sample_steps"}, Label: "Steps", Min: f64(1), Max: f64(100), Default: caps.DefaultSteps})
	}
	if caps.UsesGuidance && can("guidance") {
		in = append(in, Input{ID: "guidance", Type: TypeFloat, Bind: Bind{"guidance"}, Label: "Guidance", Min: f64(0), Max: f64(10), Step: 0.1, Default: 3.5})
	} else if can("cfg_scale") {
		in = append(in, Input{ID: "cfg", Type: TypeFloat, Bind: Bind{"cfg_scale"}, Label: "CFG scale", Min: f64(1), Max: f64(20), Step: 0.1, Default: caps.DefaultCFG})
	}
	if can("init_image") && can("strength") && !can("ref_images") {
		in = append(in, Input{ID: "strength", Type: TypeFloat, Bind: Bind{"strength"}, Label: "Denoise strength", Min: f64(0), Max: f64(1), Step: 0.01, Default: 0.75,
			Help: "How much of the init image is replaced."})
	}
	if can("sample_method") {
		in = append(in, Input{ID: "sampler", Type: TypeEnum, Bind: Bind{"sample_method"}, Label: "Sampler",
			Options: opts("euler", "euler_a", "er_sde", "dpm++2m", "dpm++2m_sde", "res_multistep", "heun", "lcm"), Default: caps.DefaultSampler})
	}
	if can("scheduler") {
		in = append(in, Input{ID: "scheduler", Type: TypeEnum, Bind: Bind{"scheduler"}, Label: "Scheduler", Advanced: true,
			Options: opts("default", "karras", "exponential", "sgm_uniform", "beta", "kl_optimal", "simple"), Default: "default"})
	}
	sizes := []EnumOption{}
	if caps.DefaultSize == "match_input" {
		sizes = append(sizes, EnumOption{Value: "match_input"})
	}
	for _, s := range sizeOptions(caps) {
		sizes = append(sizes, EnumOption{Value: s})
	}
	mult := caps.MultipleOf
	if mult == 0 {
		mult = 16
	}
	in = append(in, Input{ID: "size", Type: TypeSize, Bind: Bind{"width", "height"}, Label: "Size", Options: sizes, Default: caps.DefaultSize, MultipleOf: mult})
	in = append(in, Input{ID: "seed", Type: TypeSeed, Bind: Bind{"seed"}, Label: "Seed", Default: -1,
		SeedModes: []string{"random", "fixed", "increment"}})
	if can("batch_count") {
		in = append(in, Input{ID: "batch_count", Type: TypeInt, Bind: Bind{"batch_count"}, Label: "Batch count", Min: f64(1), Max: f64(16), Default: 1, Advanced: true})
	}
	if can("hires") && generates {
		on := map[string]any{"hires": true}
		in = append(in,
			Input{ID: "hires", Type: TypeBool, Bind: Bind{"hires"}, Label: "Highres fix", Advanced: true, Default: false,
				Help: "Upscales the image and refines it at the larger size."},
			Input{ID: "hires_scale", Type: TypeFloat, Bind: Bind{"hires_scale"}, Label: "Highres scale", Advanced: true,
				Min: f64(1), Max: f64(4), Step: 0.05, Default: 1.5, VisibleIf: on},
			Input{ID: "hires_strength", Type: TypeFloat, Bind: Bind{"hires_strength"}, Label: "Highres denoise", Advanced: true,
				Min: new(0.05), Max: f64(1), Step: 0.01, Default: 0.5, VisibleIf: on},
			Input{ID: "hires_upscaler", Type: TypeEnum, Bind: Bind{"hires_upscaler"}, Label: "Highres upscaler", Advanced: true,
				Options: opts("latent", "latent_bicubic", "lanczos"), Default: "latent", VisibleIf: on,
				Help: "Add an upscaler model under Model files and the option \"model\" to use it."})
	}
	if can("loras") {
		in = append(in, Input{ID: "loras", Type: TypeLoRAStack, Bind: Bind{"loras"}, Label: "LoRAs", AllowExternal: true,
			Max: f64(4), StrengthRange: &NumericRange{Min: -2, Max: 2, Step: 0.05}})
	}
	return in
}

func sizeOptions(caps engine.Capability) []string {
	if len(caps.SizeOptions) > 0 {
		return caps.SizeOptions
	}
	if strings.HasPrefix(caps.Key, "sd1") {
		return []string{"512x512", "512x768", "768x512"}
	}
	if strings.HasPrefix(caps.Key, "qwen") {
		return []string{"1024x1024", "1328x1328", "1664x928", "928x1664"}
	}
	return []string{"1024x1024", "1152x896", "896x1152", "1344x768", "768x1344"}
}

func opts(values ...string) []EnumOption {
	out := make([]EnumOption, len(values))
	for i, v := range values {
		out[i] = EnumOption{Value: v}
	}
	return out
}

// PruneEmptyOptional removes text encoders whose role the architecture
// doesn't require and whose path is empty: leftovers of an optional slot
// nobody filled in. It reports whether it removed any.
func PruneEmptyOptional(m *Manifest) bool {
	caps, ok := engine.Lookup(m.Architecture)
	if !ok {
		return false
	}
	kept := m.Components.TextEncoders[:0]
	removed := false
	for _, te := range m.Components.TextEncoders {
		if te.Path.IsEmpty() && !containsStr(caps.RequiredRoles, te.Role) {
			removed = true
			continue
		}
		kept = append(kept, te)
	}
	m.Components.TextEncoders = kept
	return removed
}
