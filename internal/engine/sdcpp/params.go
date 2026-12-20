package sdcpp

/*
#include "stable-diffusion.h"
*/
import "C"

import (
	"errors"
	"image"

	"crucible/internal/engine"
)

// A generation owns the option set and any image tensors referenced by
// it. They must stay alive until the native call has returned.
type generation struct {
	opt
	owned  []*C.sd_tensor_t
	inputs hostInputs
}

func (g *generation) free() {
	g.opt.free()
	for _, tensor := range g.owned {
		C.sd_tensor_free(tensor)
	}
	g.owned = nil
}

func generationOptions(p engine.Params, caps engine.Capability, refShort int) (*generation, error) {
	g := new(generation)
	if caps.Video {
		if err := p.ValidateVideo(caps); err != nil {
			return nil, err
		}
		g.p = C.sd_vid_gen_opt_create()
	} else {
		if p.VideoFrames != 0 {
			return nil, errors.New("video requested from an image model")
		}
		g.p = C.sd_img_gen_opt_create()
	}
	if g.p == nil {
		return nil, errors.New(lastError())
	}
	inputs, err := setParams(&g.opt, p, refShort, &g.owned)
	if err != nil {
		g.free()
		return nil, err
	}
	g.inputs = inputs
	return g, nil
}

// setParams fills generation options from the job. Zero values are
// left unset so sd.cpp applies the model's defaults; tensors it creates
// are appended to owned for the caller to free. Reference images are shrunk
// to a short side of refShort when it is above 0.
func setParams(o *opt, p engine.Params, refShort int, owned *[]*C.sd_tensor_t) (hostInputs, error) {
	var in hostInputs
	o.str("prompt", p.Prompt)
	if p.NegativePrompt != "" {
		o.str("negative_prompt", p.NegativePrompt)
	}
	o.int("width", int64(p.Width))
	o.int("height", int64(p.Height))
	o.int("seed", p.Seed)
	if p.VideoFrames > 0 {
		o.int("video_frames", int64(p.VideoFrames))
		o.int("fps", int64(p.FPS))
	} else if p.BatchCount > 0 {
		o.int("batch_count", int64(p.BatchCount))
	}
	if p.SampleMethod != "" {
		o.str("sample.method", p.SampleMethod)
	}
	if sig, ok := engine.SigmaPresets[p.Scheduler]; ok && len(p.Sigmas) == 0 {
		o.floats("sample.sigmas", f32(sig))
	} else if len(p.Sigmas) > 0 {
		o.floats("sample.sigmas", f32(p.Sigmas))
	} else {
		if p.Scheduler != "" && p.Scheduler != "default" {
			o.str("sample.scheduler", p.Scheduler)
		}
		if p.SampleSteps > 0 {
			o.int("sample.steps", int64(p.SampleSteps))
		}
	}
	if p.CFGScale > 0 {
		o.float("sample.guidance.txt_cfg", p.CFGScale)
	}
	if p.ImgCFGScale > 0 {
		o.float("sample.guidance.img_cfg", p.ImgCFGScale)
	}
	if p.Guidance > 0 {
		o.float("sample.guidance.distilled_guidance", p.Guidance)
	}
	if p.ClipSkip != 0 {
		o.int("clip_skip", int64(p.ClipSkip))
	}
	if p.Eta > 0 {
		o.float("sample.eta", p.Eta)
	}
	if p.FlowShift > 0 {
		o.float("sample.flow_shift", p.FlowShift)
	}
	if p.InitImage != "" {
		if p.Strength > 0 {
			o.float("strength", p.Strength)
		}
		t, err := imageTensor(p.InitImage, false, 0, image.Pt(p.Width, p.Height))
		if err != nil {
			return in, err
		}
		*owned = append(*owned, t)
		in.init = t
		o.tensor("init_image", t)
	}
	if p.EndImage != "" {
		t, err := imageTensor(p.EndImage, false, 0, image.Pt(p.Width, p.Height))
		if err != nil {
			return in, err
		}
		*owned = append(*owned, t)
		o.tensor("end_image", t)
	}
	if p.Mask != "" {
		t, err := imageTensor(p.Mask, true, 0, image.Pt(p.Width, p.Height))
		if err != nil {
			return in, err
		}
		*owned = append(*owned, t)
		in.mask = t
		o.tensor("mask_image", t)
	}
	var refs []*C.sd_tensor_t
	for _, path := range p.RefImages {
		t, err := imageTensor(path, false, refShort, image.Point{})
		if err != nil {
			return in, err
		}
		*owned = append(*owned, t)
		refs = append(refs, t)
	}
	o.tensors("ref_images", refs)
	in.refs = refs
	var ls []lora
	for _, l := range p.LoRAs {
		ls = append(ls, lora{path: l.Path, strength: float32(l.Strength)})
	}
	o.loras("loras", ls)
	setHires(o, p.Hires)
	return in, o.err
}

// hostInputs are the image tensors of a request, which a generated program
// takes as input_image, input_mask and reference_<n>.
type hostInputs struct {
	init, mask *C.sd_tensor_t
	refs       []*C.sd_tensor_t
}

func f32(v []float64) []float32 {
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(x)
	}
	return out
}

// setHires adds the highres-fix pass.
func setHires(o *opt, h *engine.Hires) {
	if h == nil || !h.Enabled {
		return
	}
	o.bool("hires.enabled", true)
	if h.Upscaler != "" {
		o.str("hires.upscaler", h.Upscaler)
	}
	if h.ModelPath != "" {
		o.str("hires.model_path", h.ModelPath)
	}
	if h.Scale > 0 {
		o.float("hires.scale", h.Scale)
	}
	if h.Steps > 0 {
		o.int("hires.steps", int64(h.Steps))
	}
	if h.Strength > 0 {
		o.float("hires.denoising_strength", h.Strength)
	}
	o.floats("hires.sigmas", f32(h.Sigmas))
}

// CheckOptions exercises image and video option setters without loading
// model weights. Called only by the isolated installation probe.
func CheckOptions() error {
	for _, arch := range []string{"sdxl", "wan", "minimax-h3"} {
		caps, _ := engine.Lookup(arch)
		p := engine.Params{Prompt: "test", Width: 256, Height: 256, Seed: 42, SampleMethod: "euler", SampleSteps: 10, CFGScale: 6, BatchCount: 1}
		if caps.Audio {
			p.VideoFrames, p.FPS, p.FlowShift = engine.H3Frames, engine.H3FPS, 12
			contextOptions := opt{p: C.sd_ctx_opt_create()}
			if contextOptions.p == nil {
				return errors.New(lastError())
			}
			contextOptions.str("audio_vae_path", "probe.safetensors")
			contextOptions.free()
			if contextOptions.err != nil {
				return contextOptions.err
			}
		} else if caps.Video {
			p.VideoFrames, p.FPS, p.FlowShift = 33, 16, 3
		}
		g, err := generationOptions(p, caps, 0)
		if err != nil {
			return err
		}
		g.free()
	}
	return nil
}
