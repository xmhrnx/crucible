package editor

import (
	"strconv"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

var quantizeBits = []string{"0", "3", "4", "5", "6", "8"}

// mlxEngineSection edits the MLX backend's load options: which mflux
// model, its family for a third-party one, and load-time quantization.
func mlxEngineSection(d *Draft) giode.Element {
	o := d.M.EngineOptions
	return components.Section("MLX options", components.Badge("reload on change", theme.Warning),
		giode.Grid(giode.Styles{Width: -1, GridColumns: "1fr 1fr 1fr", Gap: theme.Gap4},
			props.Mono(d.Key("/engine_options/mlx_model"), "mflux model or Hugging Face repo", "architecture default",
				d.Issues.At("/engine_options/mlx_model"), func() string { return o.MLXModel }, func(v string) { o.MLXModel = v; d.Changed() }),
			props.Mono(d.Key("/engine_options/mlx_base_model"), "Base model of a third-party repo", "e.g. dev, schnell, qwen-image",
				d.Issues.At("/engine_options/mlx_base_model"), func() string { return o.MLXBaseModel }, func(v string) { o.MLXBaseModel = v; d.Changed() }),
			props.Select(d.Key("/engine_options/quantize"), "Quantize at load", d.Issues.At("/engine_options/quantize"),
				quantizeBits, []string{"off", "3-bit", "4-bit", "5-bit", "6-bit", "8-bit"},
				func() string { return strconv.Itoa(o.Quantize) }, func(v string) { o.Quantize, _ = strconv.Atoi(v); d.Changed() }),
		),
	)
}
