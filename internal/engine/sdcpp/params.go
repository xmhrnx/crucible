package sdcpp

/*
#include "stable-diffusion.h"
*/
import "C"

import (
	"image"

	"crucible/internal/engine"
)

// setParams fills image generation options from the job. Zero values are
// left unset so sd.cpp applies the model's defaults; tensors it creates
// are appended to owned for the caller to free. Reference images are shrunk
// to a short side of refShort when it is above 0.
func setParams(o *opt, p engine.Params, refShort int, owned *[]*C.sd_tensor_t) error {
	o.str("prompt", p.Prompt)
	if p.NegativePrompt != "" {
		o.str("negative_prompt", p.NegativePrompt)
	}
	o.int("width", int64(p.Width))
	o.int("height", int64(p.Height))
	o.int("seed", p.Seed)
	if p.BatchCount > 0 {
		o.int("batch_count", int64(p.BatchCount))
	}
	if p.SampleMethod != "" {
		o.str("sample.method", p.SampleMethod)
	}
	if sig, ok := sigmaPresets[p.Scheduler]; ok {
		o.floats("sample.sigmas", sig)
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
			return err
		}
		*owned = append(*owned, t)
		o.tensor("init_image", t)
	}
	if p.Mask != "" {
		t, err := imageTensor(p.Mask, true, 0, image.Pt(p.Width, p.Height))
		if err != nil {
			return err
		}
		*owned = append(*owned, t)
		o.tensor("mask_image", t)
	}
	var refs []*C.sd_tensor_t
	for _, path := range p.RefImages {
		t, err := imageTensor(path, false, refShort, image.Point{})
		if err != nil {
			return err
		}
		*owned = append(*owned, t)
		refs = append(refs, t)
	}
	o.tensors("ref_images", refs)
	var ls []lora
	for _, l := range p.LoRAs {
		ls = append(ls, lora{path: l.Path, strength: float32(l.Strength)})
	}
	o.loras("loras", ls)
	return o.err
}
