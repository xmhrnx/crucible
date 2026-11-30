package sdcpp

// sigmaPresets are the named schedules sd.cpp's CLI accepts for --sigmas
// (examples/common/common.cpp). The C API takes the values, so manifests
// name a preset as their scheduler and the adapter expands it.
var sigmaPresets = map[string][]float32{
	"qwen-image-2.1-turbo": {1.0, 0.978453, 0.95418, 0.926626, 0.89508, 0.845148, 0.704534, 0.414568, 0.0},
	"p-h3-image":           {1.0, 0.984753, 0.967905, 0.951688, 0.925372, 0.881923, 0.810083, 0.528718, 0.0},
	"minimax-h3-image":     {1.0, 0.9675236940383911, 0.8875485062599182, 0.75, 0.5327739119529724, 0.23200887441635132, 0.0},
	"hyperflow-h3-flash-4": {1.0, 0.962575853, 0.755781889, 0.312497854, 0.0},
	"hyperflow-h3-flash-6": {1.0, 0.982655942, 0.914642572, 0.674755692, 0.385223746, 0.159055337, 0.0},
	"hyperflow-h3-flash-8": {1.0, 0.993909776, 0.9842875, 0.966063678, 0.923076928, 0.834942341, 0.696852028, 0.468753338, 0.0},
}

// SigmaPresets lists the preset names, for validation.
func SigmaPresets() []string {
	out := make([]string, 0, len(sigmaPresets))
	for k := range sigmaPresets {
		out = append(out, k)
	}
	return out
}
