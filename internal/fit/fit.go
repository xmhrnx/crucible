// Package fit estimates whether a manifest's model fits the machine: the
// weights of each phase plus its working memory against the GPU's memory,
// and all weights against system RAM. stable-diffusion.cpp loads one model
// per phase (text encoder, diffusion, VAE) when they don't fit together,
// and streams a model that doesn't fit alone in segments every step.
package fit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/hwinfo"
	"crucible/internal/manifest"
)

// Level is how serious a note is.
type Level int

// Levels, mildest first.
const (
	OK Level = iota
	Info
	Warning
	Error
)

// Note is one finding.
type Note struct {
	Level  Level
	Title  string
	Detail string
}

// Report is the estimate for one manifest at one output size and clip length.
type Report struct {
	Notes []Note
	// Worst is the most serious note's level.
	Worst Level
	// GPU is the memory budget used, Weights the model files in total,
	// Diffusion the diffusion phase's weights plus working memory.
	GPU, RAM, Weights, Diffusion int64
	// Unknown counts files whose size isn't known yet.
	Unknown int
}

func (r *Report) add(l Level, title, detail string, args ...any) {
	r.Notes = append(r.Notes, Note{Level: l, Title: title, Detail: fmt.Sprintf(detail, args...)})
	if l > r.Worst {
		r.Worst = l
	}
}

const gb = 1 << 30

func gbs(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/1e9) }

// workingMemory is a rough working-memory estimate per phase, in GB:
// base + per megapixel of the output, with flash attention.
var workingMemory = map[string][2]float64{
	"sd1": {0.3, 0.8}, "sdxl": {0.5, 0.9}, "sd3": {0.6, 1.0},
	"flux-dev": {0.6, 1.0}, "flux-kontext": {0.8, 1.6},
	"qwen-image": {0.8, 1.1}, "qwen-image-edit": {1.0, 1.6},
	"minimax-h3-image": {1.2, 0.25},
}

// atLoadFactor is the size of an f16/bf16 file after the weight_type
// engine option quantizes it at load.
var atLoadFactor = map[string]float64{
	"q8_0": 0.53, "q6_K": 0.41, "q5_K": 0.35, "q5_0": 0.34, "q5_1": 0.38,
	"q4_K": 0.29, "q4_0": 0.28, "q4_1": 0.31, "q3_K": 0.22, "q2_K": 0.17, "f16": 1, "bf16": 1, "f32": 2,
}

type phase struct {
	weights int64
	onCPU   bool
}

// Check estimates whether m runs on hw at width×height.
func Check(m *manifest.Manifest, base string, hw hwinfo.Info, width, height int) Report {
	return CheckClip(m, base, hw, width, height, 0)
}

// CheckClip includes temporal buffers when the requested frame count is known.
func CheckClip(m *manifest.Manifest, base string, hw hwinfo.Info, width, height, frames int) Report {
	var r Report
	if m.IsMLX() {
		// mflux's memory use isn't modelled; a model folder's size says
		// little about it after load-time quantization.
		return r
	}
	opts := engine.Options{}
	if m.EngineOptions != nil {
		opts = *m.EngineOptions
	}
	te, dit, vae := phase{onCPU: opts.KeepTextEncoderOnCPU}, phase{}, phase{onCPU: opts.KeepVAEOnCPU}
	for _, s := range manifest.Slots(m) {
		n, known := slotSize(s, base, opts.WeightType)
		if !known {
			r.Unknown++
		}
		switch {
		case s.Role == "model" || s.Role == "diffusion_model":
			dit.weights += n
		case s.Role == "vae" || s.Role == "audio_vae":
			vae.weights += n
		case s.Role == "preview_decoder" || s.Role == "upscaler" || strings.HasPrefix(s.Role, "detector:") || strings.HasPrefix(s.Role, "lora:"):
		default:
			te.weights += n
		}
	}
	r.Weights = te.weights + dit.weights + vae.weights
	mp := float64(width*height) / 1e6
	if mp <= 0 {
		mp = 1
	}
	r.RAM = hw.RAM
	if hw.Unified && m.Architecture == "minimax-h3-image" && m.Backend != "torch" {
		vae.onCPU = true // the app runs it there (see the sdcpp backend)
	}

	if hw.Accelerator == "cpu" {
		r.add(Warning, "No supported GPU found", "It runs on the CPU, many times slower than on a GPU.")
	}
	budget := hw.VRAM
	if !hw.Unified && budget > 0 {
		budget -= 600 << 20 // the desktop and the driver keep some
	}
	if v := maxVRAM(opts.MaxVRAM); v > 0 {
		if hw.VRAM > 0 && v > hw.VRAM && !hw.Unified {
			r.add(Error, "max_vram is more than the GPU has",
				"The manifest allows %s but the GPU has %s; allocations past it fail.", gbs(v), gbs(hw.VRAM))
		}
		if budget == 0 || v < budget {
			budget = v
		}
	}
	r.GPU = budget
	if caps, _ := engine.Lookup(m.Architecture); caps.Video &&
		frames >= 5 && frames <= 161 && r.Unknown == 0 && dit.weights > 0 && opts.FlashAttention {
		r.checkVideo(hw, opts, te, dit, vae, mp, frames, caps.Audio)
		return r
	}
	wm, estimated := workingMemory[m.Architecture]
	ditWork := int64((wm[0] + wm[1]*mp) * gb)
	teWork := int64(600 << 20)
	vaeWork := int64((0.6 + 0.4*mp) * gb)
	if !opts.VAETiling && m.Architecture != "minimax-h3-image" {
		vaeWork = int64((0.8 + 2.2*mp) * gb)
	}
	r.Diffusion = dit.weights + ditWork
	torch := m.Backend == "torch"
	if !estimated {
		r.add(Info, "Working memory unknown", "The model files total %s. Generation requires additional memory that has not been measured for this architecture.", gbs(r.Weights))
	} else if budget > 0 && hw.Accelerator != "cpu" {
		checkGPU(&r, hw, opts, torch, budget, te, dit, vae, teWork, ditWork, vaeWork)
	} else if hw.Accelerator != "cpu" {
		r.add(Info, "GPU memory unknown", "Set it in Settings → Downloads to get fit warnings for this GPU.")
	}
	checkRAM(&r, hw, budget, te, dit, vae, ditWork)
	if r.Unknown > 0 {
		r.add(Info, "Some sizes are unknown", "%d file(s) aren't here yet and the manifest doesn't give their size; the estimate leaves them out.", r.Unknown)
	}
	return r
}

func checkGPU(r *Report, hw hwinfo.Info, opts engine.Options, torch bool, budget int64, te, dit, vae phase, teWork, ditWork, vaeWork int64) {
	ditNeed := dit.weights + ditWork
	streamed := "It's streamed through the GPU in segments every step, which is several times slower; a smaller quantization fits."
	if torch {
		streamed = "ComfyUI loads part of it and streams the rest from system memory each step, which is slower; a smaller quantization fits."
	}
	switch {
	case ditNeed > budget && opts.DisableSegmentedCompute && hw.Unified && !torch:
		r.add(Error, "The diffusion model won't fit",
			"It needs about %s (weights %s + working memory %s) and the GPU budget is %s. \"Never split\" is on, so it fails instead of streaming; turn it off or use a smaller quantization.",
			gbs(ditNeed), gbs(dit.weights), gbs(ditWork), gbs(budget))
	case dit.weights > budget*2 && !hw.Unified:
		r.add(Warning, "The diffusion model is far larger than the GPU",
			"%s of weights for a %s budget. %s", gbs(dit.weights), gbs(budget), streamed)
	case ditNeed > budget:
		r.add(Warning, "The diffusion model only partly fits",
			"It needs about %s (weights %s + working memory %s) and the GPU budget is %s. %s",
			gbs(ditNeed), gbs(dit.weights), gbs(ditWork), gbs(budget), streamed)
	}
	if !te.onCPU && te.weights+teWork > budget {
		r.add(Warning, "The text encoder only partly fits",
			"It needs about %s and the GPU budget is %s; prompt encoding streams it in segments (slower). keep_text_encoder_on_cpu runs it on the CPU instead.",
			gbs(te.weights+teWork), gbs(budget))
	}
	if !vae.onCPU && vae.weights+vaeWork > budget {
		r.add(Warning, "The VAE only partly fits", "Turn on vae_tiling to decode in tiles with much less memory.")
	}
	gpuWeights := dit.weights
	if !te.onCPU {
		gpuWeights += te.weights
	}
	if !vae.onCPU {
		gpuWeights += vae.weights
	}
	peak := max(ditWork, teWork, vaeWork)
	switch {
	case ditNeed <= budget && gpuWeights+peak <= budget:
		r.add(OK, "Fits in GPU memory", "About %s of %s: every model stays loaded between runs.", gbs(gpuWeights+peak), gbs(budget))
	case ditNeed <= budget && !hw.Unified:
		r.add(Info, "Fits one model at a time",
			"All models together need about %s and about %s of GPU memory is usable, so the text encoder and the diffusion model take turns in GPU memory; each run spends a few seconds moving them.",
			gbs(gpuWeights+peak), gbs(budget))
	}
	if opts.OffloadParamsToCPU {
		r.add(Info, "Weights kept in system memory", "offload_params_to_cpu saves GPU memory but every phase copies weights to the GPU first.")
	}
}

func checkRAM(r *Report, hw hwinfo.Info, budget int64, te, dit, vae phase, ditWork int64) {
	if hw.RAM <= 0 {
		return
	}
	total := te.weights + dit.weights + vae.weights
	var need int64
	if hw.Unified {
		// Everything lives in the same memory, with macOS and the app on top.
		need = total + ditWork + 9*gb/2
	} else {
		// What doesn't stay in VRAM waits in RAM, plus the app.
		need = total - max(budget, 0) + 3*gb
		if te.onCPU {
			need += te.weights / 2 // compute buffers on the CPU
		}
	}
	checkRAMBudget(r, hw.RAM, need)
}

func checkRAMBudget(r *Report, ram, need int64) {
	switch {
	case need > ram:
		r.add(Error, "Not enough system memory",
			"It needs about %s of memory and the machine has %s: it can crash or be killed by the system. Use smaller quantizations.", gbs(need), gbs(ram))
	case need > ram*85/100:
		r.add(Warning, "Tight on system memory",
			"It needs about %s of %s; close other apps, or it may swap and slow down a lot.", gbs(need), gbs(ram))
	}
}

// slotSize is a slot's size on disk, or its download's size; quantizing
// at load (weight_type) shrinks f16/bf16 files.
func slotSize(s manifest.Slot, base, wtype string) (int64, bool) {
	files, _ := s.Path.Expand(base)
	var n int64
	known := true
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			n += st.Size()
			continue
		}
		if s.Download != nil && s.Download.Size > 0 {
			n += s.Download.Size
			continue
		}
		known = false
	}
	if len(files) == 0 && s.Download != nil {
		n, known = s.Download.Size, s.Download.Size > 0
	}
	if f, ok := atLoadFactor[wtype]; ok && len(files) > 0 && !strings.EqualFold(filepath.Ext(files[0]), ".gguf") {
		n = int64(float64(n) * f)
	}
	return n, known
}

func maxVRAM(s string) int64 {
	var f float64
	if _, err := fmt.Sscan(s, &f); err != nil || f <= 0 {
		return 0
	}
	return int64(f * gb)
}
