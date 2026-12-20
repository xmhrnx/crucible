package fit

import (
	"crucible/internal/engine"
	"crucible/internal/hwinfo"
)

// Wan and HunyuanVideo compress four frames into each temporal step after
// the first. Reserve 2 GiB for fixed buffers and half a GiB per latent step
// per output megapixel. This is a planning allowance with flash attention,
// not a measured peak. Allow for a full 128-channel fp16 decode buffer too.
func (r *Report) checkVideo(hw hwinfo.Info, opts engine.Options, te, dit, vae phase, mp float64, frames int, audio bool) {
	steps := 1 + (frames-1)/4
	work := int64((2 + 0.5*mp*float64(steps)) * gb)
	decode := gb + int64(mp*1e6*float64(frames)*128*2)
	if audio {
		// H3 packs audio with the visual sequence. Budget an extra
		// attention group and stereo decode workspace for the base clip.
		work += 2 * gb
		decode += gb / 2
		r.add(Info, "Audio and video estimate", "Includes both VAEs. Additional reference media increases peak memory.")
	}
	r.Diffusion = dit.weights + work
	vae.onCPU = vae.onCPU || hw.Unified // 3D VAE on Metal
	var cpuWeights int64
	if te.onCPU {
		cpuWeights += te.weights
	}
	if vae.onCPU {
		cpuWeights += vae.weights
	}
	peak := work
	if !vae.onCPU {
		peak = max(peak, decode)
	}
	all := r.Weights - cpuWeights + peak
	switch {
	case hw.Accelerator == "cpu":
	case r.GPU <= 0:
		r.add(Info, "GPU memory unknown", "Set it in Settings → Downloads to get fit warnings for this GPU.")
	case work >= r.GPU || (!vae.onCPU && vae.weights+decode > r.GPU):
		r.add(Error, "Clip buffers exceed GPU memory", "Try fewer frames or a smaller resolution.")
	case r.Diffusion > r.GPU && hw.Unified && opts.DisableSegmentedCompute:
		r.add(Error, "The diffusion model won't fit", "Enable segmented compute or use a smaller model.")
	case r.Diffusion > r.GPU:
		r.add(Warning, "The diffusion model only partly fits", "Diffusion needs about %s of a %s GPU budget. Streaming weights each step slows generation.", gbs(r.Diffusion), gbs(r.GPU))
	case !te.onCPU && te.weights+gb > r.GPU:
		r.add(Warning, "The text encoder only partly fits", "Run the text encoder on the CPU if system memory allows.")
	case all > r.GPU || opts.OffloadParamsToCPU:
		r.add(Info, "Fits one model at a time", "Moving weights between phases saves GPU memory and slows generation.")
	case te.onCPU:
		r.add(Warning, "The text encoder runs on the CPU", "Prompt encoding is slower. Diffusion needs about %s of a %s GPU budget.", gbs(r.Diffusion), gbs(r.GPU))
	default:
		r.add(OK, "Fits in GPU memory", "Estimated GPU usage is %s of %s for %d frames.", gbs(all), gbs(r.GPU), frames)
	}

	// Shared memory holds every weight plus the largest working set.
	// On discrete GPUs, reserve host space for weights outside VRAM.
	need := max(cpuWeights, r.Weights-max(0, r.GPU-peak)) + 3*gb
	if te.onCPU {
		need += gb
	}
	if vae.onCPU {
		need += decode
	}
	if opts.OffloadParamsToCPU {
		need = max(need, r.Weights+3*gb)
	}
	if hw.Unified || hw.Accelerator == "cpu" {
		need = r.Weights + max(work, decode) + 9*gb/2
	}
	if hw.RAM > 0 {
		checkRAMBudget(r, hw.RAM, need)
	}
}
