package sdcpp

/*
#include <stdlib.h>
#include "stable-diffusion.h"
#include "bridge.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"crucible/internal/engine"
)

func init() {
	engine.Register("sdcpp", func() (engine.Backend, error) { return New() })
}

// Backend holds one sd.cpp context. Its weights live in C or GPU memory
// and are freed by Unload.
type Backend struct {
	ctx  *C.sd_ctx_t
	spec engine.LoadSpec
}

// New loads stable-diffusion.cpp's library and returns an unloaded backend.
func New() (*Backend, error) {
	if err := open(); err != nil {
		return nil, err
	}
	C.crucible_install_log()
	return &Backend{}, nil
}

// Name is the backend's id.
func (b *Backend) Name() string { return "sdcpp" }

// Version is the pinned sd.cpp commit.
func (b *Backend) Version() string { return C.GoString(C.sd_commit()) }

// Device names the compute devices ggml found, e.g. "MTL0 (Apple M3 Max)".
func (b *Backend) Device() string {
	n := C.sd_list_devices(nil, 0)
	if n == 0 {
		return "CPU"
	}
	buf := (*C.char)(C.malloc(n + 1))
	defer C.free(unsafePointer(buf))
	C.sd_list_devices(buf, n+1)
	var names []string
	for line := range strings.SplitSeq(C.GoString(buf), "\n") {
		if name, desc, ok := strings.Cut(line, "\t"); ok {
			names = append(names, fmt.Sprintf("%s (%s)", name, desc))
		}
	}
	if len(names) == 0 {
		names = []string{"CPU"}
	}
	out := strings.Join(names, ", ")
	if !strings.Contains(out, "Vulkan") && !strings.Contains(out, "CUDA") && !strings.Contains(out, "MTL") {
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			return out
		}
		switch builtBackend {
		case "vulkan", "cuda":
			out += " — this " + builtBackend + " build found no GPU (check the graphics driver)"
		case "cpu":
			out += " — CPU-only build; reinstall the engine in Settings → Engines for the GPU build"
		default:
			out += " — CPU-only build, or installed before the backend was recorded; reinstall the engine in Settings → Engines"
		}
	}
	return out
}

// CanCancel: sd_cancel_generation stops a run cleanly.
func (b *Backend) CanCancel() bool { return true }

// Memory isn't reported by the C API.
func (b *Backend) Memory() engine.Memory { return engine.Memory{} }

// roleKeys maps manifest component roles to context option keys.
var roleKeys = map[string]string{
	"model":                 "model_path",
	"diffusion_model":       "diffusion_model_path",
	"vae":                   "vae_path",
	"audio_vae":             "audio_vae_path",
	"clip_l":                "clip_l_path",
	"clip_g":                "clip_g_path",
	"t5xxl":                 "t5xxl_path",
	"llm":                   "llm_path",
	"embeddings_connectors": "embeddings_connectors_path",
	"llm_vision":            "llm_vision_path",
	"clip_vision":           "clip_vision_path",
	"preview_decoder":       "taesd_path",
}

// Load creates the context. sd.cpp loads weights lazily on the first
// generation; the model type is probed here so a wrong file fails now.
func (b *Backend) Load(ctx context.Context, spec engine.LoadSpec, cb engine.Callbacks) error {
	if err := b.Unload(); err != nil {
		return err
	}
	o := opt{p: C.sd_ctx_opt_create()}
	defer o.free()
	for role, files := range spec.Files {
		key, ok := roleKeys[role]
		if !ok {
			return fmt.Errorf("stable-diffusion.cpp has no %s component", role)
		}
		if len(files) != 1 {
			return fmt.Errorf("%s: stable-diffusion.cpp loads one file per component, got %d", role, len(files))
		}
		o.str(key, files[0])
	}
	opts := spec.Options
	threads := int64(opts.Threads)
	if threads <= 0 {
		threads = int64(C.sd_get_num_physical_cores())
	}
	o.int("n_threads", threads)
	if opts.FlashAttention {
		o.str("flash_attn_mode", "on")
	}
	if opts.WeightType != "" && opts.WeightType != "auto" {
		o.str("wtype", opts.WeightType)
	}
	if opts.RNG != "" {
		o.str("rng_type", opts.RNG)
	}
	if opts.ModelArgs != "" {
		o.str("model_args", opts.ModelArgs)
	}
	if opts.MaxVRAM != "" {
		o.str("max_vram", opts.MaxVRAM)
	}
	if opts.DisableSegmentedCompute {
		if b.discreteGPU() {
			// sd.cpp splits only what doesn't fit in VRAM; refusing to
			// split there can only turn a slower run into a failure.
			if cb.Log != nil {
				cb.Log(3, "ignoring \"Never split the model into segments\" on a discrete GPU: models larger than its memory are run in segments")
			}
		} else {
			o.bool("disable_segmented_compute", true)
		}
	}
	if mode := opts.LoRAApplyMode; mode != "" && mode != "auto" {
		if mode == "immediately" && quantizedWeights(spec.Files) {
			// Merging writes the result back in the weights' own format;
			// GPU backends can't write K-quants, and sd.cpp aborts.
			if cb.Log != nil {
				cb.Log(3, "lora_apply_mode \"immediately\" can't merge into quantized (GGUF) weights on the GPU; applying LoRAs at runtime")
			}
		} else {
			o.str("lora_apply_mode", mode)
		}
	}
	if opts.VAETiling && vaeTilesItself(spec.Architecture) && cb.Log != nil {
		cb.Log(3, "ignoring vae_tiling: this model's VAE always tiles with its own overlap, and the option would double the overlap and the VAE's work")
	}
	var onCPU []string
	if opts.KeepTextEncoderOnCPU || b.int8TextEncoderOnMetal(spec.Files, cb) {
		onCPU = append(onCPU, "te=cpu")
	}
	if opts.KeepVAEOnCPU || b.vae3DOnMetal(spec.Architecture) {
		onCPU = append(onCPU, "vae=cpu")
	}
	if len(onCPU) > 0 {
		o.str("backend", strings.Join(onCPU, ","))
	}
	if opts.OffloadParamsToCPU {
		o.str("params_backend", "*=cpu")
	}
	if o.err != nil {
		return o.err
	}
	setHooks(hooks{log: cb.Log})
	defer setHooks(hooks{})
	var sctx *C.sd_ctx_t
	if err := statusErr("load", C.sd_ctx_create(o.p, &sctx)); err != nil {
		return err
	}
	C.crucible_install_callbacks(sctx)
	caps, _ := engine.Lookup(spec.Architecture)
	if caps.Video && !bool(C.sd_ctx_supports_video_generation(sctx)) {
		msg := lastError()
		C.sd_ctx_free(sctx)
		return fmt.Errorf("these files can't generate video: %s", msg)
	}
	if !caps.Video && !bool(C.sd_ctx_supports_image_generation(sctx)) {
		msg := lastError()
		C.sd_ctx_free(sctx)
		return fmt.Errorf("these files can't generate images: %s", msg)
	}
	b.ctx, b.spec = sctx, spec
	if cb.Loading != nil {
		cb.Loading("model", 1, 1)
	}
	return nil
}

// discreteGPU reports a CUDA or Vulkan device, whose memory is separate
// from the computer's.
func (b *Backend) discreteGPU() bool {
	d := b.Device()
	return strings.Contains(d, "CUDA") || strings.Contains(d, "Vulkan")
}

// int8TextEncoderOnMetal reports an INT8 text encoder on a Metal build.
// sd.cpp's INT8 matrix multiply has CPU, CUDA and Vulkan kernels but none
// for Metal, so each layer runs on the CPU against weights placed in GPU
// memory, which crashes (Qwen Image 2.1's qwen3vl_8b_int8_convrot). The
// whole encoder on the CPU works and is quick for a prompt.
func (b *Backend) int8TextEncoderOnMetal(files map[string][]string, cb engine.Callbacks) bool {
	if (runtime.GOOS != "darwin" && runtime.GOOS != "ios") || !strings.Contains(b.Device(), "MTL") {
		return false
	}
	path, ok := int8TextEncoder(files)
	if ok && cb.Log != nil {
		cb.Log(3, "running the text encoder on the CPU: "+filepath.Base(path)+" has INT8 weights, which stable-diffusion.cpp can't run on Apple GPUs")
	}
	return ok
}

func vaeTilesItself(arch string) bool {
	c, _ := engine.Lookup(arch)
	return c.VAETilesItself
}

// vae3DOnMetal reports a video-style (3-D convolution) VAE on a Metal
// build. ggml's Metal backend has no im2col_3d, so each of those
// convolutions falls back to a scalar kernel that takes minutes per image;
// the CPU's im2col + GEMM path is far faster.
func (b *Backend) vae3DOnMetal(arch string) bool {
	c, _ := engine.Lookup(arch)
	return c.VAE3D && (runtime.GOOS == "darwin" || runtime.GOOS == "ios") && strings.Contains(b.Device(), "MTL")
}

// quantizedWeights reports a GGUF diffusion model or checkpoint, which is
// quantized in practice.
func quantizedWeights(files map[string][]string) bool {
	for _, role := range []string{"diffusion_model", "model"} {
		for _, f := range files[role] {
			if strings.EqualFold(filepath.Ext(f), ".gguf") {
				return true
			}
		}
	}
	return false
}

// refShortSide is the manifest's reference_size, or the architecture's
// default. MiniMax's encoder runs every reference through Qwen3-VL at up to
// ~12.8 MP: a phone photo costs thousands of vision tokens and minutes of
// encoding, and sd.cpp then keeps its latent at a 2048 short side.
func (b *Backend) refShortSide() int {
	if n := b.spec.Options.ReferenceSize; n > 0 {
		return n
	}
	c, _ := engine.Lookup(b.spec.Architecture)
	return c.RefShortSide
}

// Unload frees the context and its weights.
func (b *Backend) Unload() error {
	if b.ctx != nil {
		C.sd_ctx_free(b.ctx)
		b.ctx = nil
	}
	return nil
}

// ModelName is sd.cpp's name for the detected model family.
func (b *Backend) ModelName() string {
	if b.ctx == nil {
		return ""
	}
	return C.GoString(C.sd_get_model_version_name(b.ctx))
}

// Generate runs one image or video job. It stops cleanly when ctx ends.
func (b *Backend) Generate(ctx context.Context, p engine.Params, cb engine.Callbacks) ([]*imageRGBA, engine.Timings, error) {
	var t engine.Timings
	if b.ctx == nil {
		return nil, t, errors.New("no model loaded")
	}
	start := time.Now()
	caps, _ := engine.Lookup(b.spec.Architecture)
	if caps.Video && cb.Video == nil {
		return nil, t, errors.New("missing video encoder")
	}
	o, err := generationOptions(p, caps, b.refShortSide())
	if err != nil {
		return nil, t, err
	}
	defer o.free()
	if err := o.addMedia(ctx, p); err != nil {
		if ctx.Err() != nil {
			return nil, t, engine.ErrCanceled
		}
		return nil, t, err
	}
	if b.spec.Options.VAETiling && !vaeTilesItself(b.spec.Architecture) {
		o.bool("vae_tiling.enabled", true)
		if o.err != nil {
			return nil, t, o.err
		}
	}

	ph := newPhases(start, &t, cb)
	setHooks(hooks{
		log: func(level int, msg string) {
			if cb.Log != nil {
				cb.Log(level, msg)
			}
		},
		stage: ph.event,
		preview: func(img *imageRGBA) {
			if cb.Preview != nil {
				cb.Preview(img)
			}
		},
	})
	defer setHooks(hooks{})

	if p.NeedsProgram() {
		out, err := b.generateProgram(ctx, &o.opt, p, o.inputs, cb)
		if err != nil {
			return nil, t, err
		}
		ph.finish()
		t.Total = time.Since(start)
		return out, t, nil
	}

	C.sd_cancel_generation(b.ctx, C.SD_CANCEL_RESET)
	// Wait for any in-flight cancellation before the worker can unload b.ctx.
	canceled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		C.sd_cancel_generation(b.ctx, C.SD_CANCEL_ALL)
		close(canceled)
	})
	var res *C.sd_result_t
	var st C.sd_status_t
	if caps.Video {
		st = C.sd_generate_video(b.ctx, o.p, &res)
	} else {
		st = C.sd_generate_image(b.ctx, o.p, &res)
	}
	if !stop() {
		<-canceled
	}
	if err := statusErr("generate", st); err != nil {
		if errors.Is(err, errCancelled) || ctx.Err() != nil {
			return nil, t, engine.ErrCanceled
		}
		return nil, t, err
	}
	defer C.sd_result_free(res)
	if caps.Video {
		ph.finish()
		err := encodeVideo(res, p, caps.Audio, cb)
		t.Total = time.Since(start)
		if ctx.Err() != nil {
			return nil, t, engine.ErrCanceled
		}
		return nil, t, err
	}
	n := int(C.sd_result_get_image_count(res))
	out := make([]*imageRGBA, 0, n)
	for i := range n {
		if img := tensorToRGBA(C.sd_result_get_image(res, C.size_t(i))); img != nil {
			out = append(out, img)
		}
	}
	if len(out) == 0 {
		return nil, t, fmt.Errorf("generate: no images returned: %s", lastError())
	}
	ph.finish()
	t.Total = time.Since(start)
	return out, t, nil
}
