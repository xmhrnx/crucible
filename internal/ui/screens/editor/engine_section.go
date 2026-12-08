package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

var weightTypes = []string{"auto", "f32", "f16", "bf16", "q8_0", "q5_0", "q5_1", "q4_0", "q4_1", "q4_K", "q5_K", "q6_K", "q3_K", "q2_K"}

// engineSection edits load-time options. Changing them reloads the model.
func engineSection(d *Draft) giode.Element {
	if d.M.Backend == "mlx" {
		return mlxEngineSection(d)
	}
	o := d.M.EngineOptions
	flag := func(ptr, label string, v *bool) giode.Element {
		return props.Bool(d.Key("/engine_options/"+ptr), label, func() bool { return *v }, func(b bool) { *v = b; d.Changed() })
	}
	return components.Section("Engine options", components.Badge("reload on change", theme.Warning),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr", Gap: theme.Gap3, RowGap: theme.Gap2},
			flag("flash_attention", "Flash attention", &o.FlashAttention),
			flag("vae_tiling", "VAE tiling", &o.VAETiling),
			flag("offload_params_to_cpu", "Offload weights to CPU", &o.OffloadParamsToCPU),
			flag("keep_text_encoder_on_cpu", "Text encoder on CPU", &o.KeepTextEncoderOnCPU),
			flag("keep_vae_on_cpu", "VAE on CPU", &o.KeepVAEOnCPU),
			flag("disable_segmented_compute", "Never split the model into segments (Apple and CPU only)", &o.DisableSegmentedCompute),
		),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr 1fr", Gap: theme.Gap4},
			props.Select(d.Key("/engine_options/weight_type"), "Weight type", d.Issues.At("/engine_options/weight_type"), weightTypes, nil,
				func() string { return or(o.WeightType, "auto") }, func(v string) { o.WeightType = v; d.Changed() }),
			props.Int(d.Key("/engine_options/threads"), "Threads (empty = auto)", d.Issues.At("/engine_options/threads"),
				func() int { return int(o.Threads) }, func(v int) { o.Threads = engine.Threads(v); d.Changed() }),
			props.Select(d.Key("/engine_options/rng"), "Noise RNG", d.Issues.At("/engine_options/rng"), []string{"cuda", "cpu", "std_default"}, nil,
				func() string { return or(o.RNG, "cuda") }, func(v string) { o.RNG = v; d.Changed() }),
		),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr 1fr", Gap: theme.Gap4},
			props.Mono(d.Key("/engine_options/max_vram"), "GPU memory budget, GiB (max_vram)", "device default", d.Issues.At("/engine_options/max_vram"),
				func() string { return o.MaxVRAM }, func(v string) { o.MaxVRAM = v; d.Changed() }),
			props.Select(d.Key("/engine_options/lora_apply_mode"), "LoRA apply mode", d.Issues.At("/engine_options/lora_apply_mode"),
				[]string{"auto", "immediately", "at_runtime"}, []string{"auto", "merge at load (faster steps)", "at runtime"},
				func() string { return or(o.LoRAApplyMode, "auto") }, func(v string) { o.LoRAApplyMode = v; d.Changed() }),
			props.Int(d.Key("/engine_options/reference_size"), "Reference image short side, px (empty = model default)", d.Issues.At("/engine_options/reference_size"),
				func() int { return o.ReferenceSize }, func(v int) { o.ReferenceSize = v; d.Changed() }),
		),
		props.Mono(d.Key("/engine_options/model_args"), "Model arguments (stable-diffusion.cpp --model-args)", "e.g. qwen_image_zero_cond_t=true",
			d.Issues.At("/engine_options/model_args"), func() string { return o.ModelArgs }, func(v string) { o.ModelArgs = v; d.Changed() }),
	)
}
