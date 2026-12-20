package engine

import "slices"

var (
	allSamplers   = slices.Concat(Samplers, TorchSamplers)
	allSchedulers = slices.Concat(Schedulers, TorchSchedulers)
)

// SamplingChoices is the ordered set of options accepted for a sampling
// bind, including per-stage and detailer inputs. Treat the result as read-only.
func SamplingChoices(backend, bind string) []string {
	if _, _, field, ok := PassBind(bind); ok {
		bind = field
	}
	var base, all []string
	switch bind {
	case "sample_method":
		base, all = Samplers, allSamplers
	case "scheduler":
		base, all = Schedulers, allSchedulers
	default:
		return nil
	}
	if backend == "torch" {
		return all
	}
	return base
}
