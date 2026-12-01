package dglprog

import (
	"errors"
	"fmt"
	"strings"

	"crucible/internal/engine"
)

// decode is the program's final "image = vae_decode(vae, to(vae, …)…)".
type decode struct {
	line    int
	toVAE   string // dit_to_vae_latents, unet_to_vae_latents …
	vaeOpts string // literal options of vae_decode (tiling …)
}

func (p *Program) decode() (decode, error) {
	i, line := p.find("image = vae_decode(vae, ")
	if i < 0 {
		return decode{}, errors.New("detailers aren't supported for this model: its program doesn't decode one image")
	}
	_, args, ok := call(strings.TrimPrefix(line, "image = "))
	if !ok || len(args) < 2 {
		return decode{}, errors.New("detailers: unexpected decode call")
	}
	to, _, ok := call(args[1])
	if !ok {
		return decode{}, errors.New("detailers: unexpected latent conversion")
	}
	return decode{line: i, toVAE: to, vaeOpts: literalOptions(args[2:])}, nil
}

// fromVAE is the inverse latent conversion.
func fromVAE(to string) string {
	if a, b, ok := strings.Cut(to, "_to_"); ok {
		return b[:len(b)-len("_latents")] + "_to_" + a + "_latents"
	}
	return "vae_to_dit_latents"
}

// predictorCall is "pos = predictor(model, cond, …)".
type predictorCall struct {
	model string
	opts  string
}

func (p *Program) predictor(name string) (predictorCall, bool) {
	_, line := p.find(name + " = predictor(")
	if line == "" {
		return predictorCall{}, false
	}
	_, args, ok := call(strings.TrimPrefix(line, name+" = "))
	if !ok || len(args) < 2 {
		return predictorCall{}, false
	}
	return predictorCall{model: args[0], opts: literalOptions(args[2:])}, true
}

// promptOptions are the literal options of the program's positive (or
// negative) prompt encoding, without its size.
func (p *Program) promptOptions(name string) string {
	_, line := p.find(name + " = encode_prompt(text, ")
	if line == "" {
		return ""
	}
	_, args, _ := call(strings.TrimPrefix(line, name+" = "))
	if len(args) < 2 {
		return ""
	}
	return literalOptions(args[2:], "width", "height")
}

// scheduleOptions are the literal options of the program's make_sigmas.
func (p *Program) scheduleOptions() string {
	_, line := p.find("full_sigmas = make_sigmas(")
	if line == "" {
		return ""
	}
	_, args, _ := call(strings.TrimPrefix(line, "full_sigmas = "))
	if len(args) < 1 {
		return ""
	}
	return literalOptions(args[1:], "latent", "steps", "scheduler")
}

// pieces are what a detail pass reuses from the program.
type pieces struct {
	dec          decode
	pos, neg     predictorCall
	guide        guidance
	posPrompt    string
	negPrompt    string
	sdxlZero     bool
	schedule     string
	samplerOpts  string
	defaultSched string
}

func (p *Program) pieces() (pieces, error) {
	var pc pieces
	var err error
	if pc.dec, err = p.decode(); err != nil {
		return pc, err
	}
	var ok bool
	if pc.pos, ok = p.predictor("pos"); !ok {
		return pc, errors.New("detailers aren't supported for this model: no positive predictor")
	}
	if pc.neg, ok = p.predictor("neg"); !ok {
		pc.neg = pc.pos
	}
	if pc.guide, err = p.guidance(); err != nil {
		return pc, err
	}
	if !pc.guide.hasCFG {
		return pc, errors.New("detailers aren't supported for this model: its guidance has no CFG scale")
	}
	pc.posPrompt = p.promptOptions("positive_text")
	pc.negPrompt = p.promptOptions("negative_text")
	if pc.negPrompt == "" {
		pc.negPrompt = pc.posPrompt
	}
	_, zero := p.find("negative = sdxl_zero_text(")
	pc.sdxlZero = zero != ""
	pc.schedule = p.scheduleOptions()
	if _, line := p.find("latent = sample("); line != "" {
		_, args, _ := call(strings.TrimPrefix(line, "latent = "))
		if len(args) > 3 {
			pc.samplerOpts = literalOptions(args[3:], "method", "rng", "observer", "base", "denoise_mask")
		}
	}
	return pc, nil
}

// ApplyDetailers runs each enabled detailer on the decoded image, in
// order. seedBase offsets each pass's seeds from the job's.
func (p *Program) ApplyDetailers(ds []engine.Detailer, job engine.Params) error {
	var on []engine.Detailer
	for _, d := range ds {
		if d.Enabled {
			on = append(on, d)
		}
	}
	if len(on) == 0 {
		return nil
	}
	pc, err := p.pieces()
	if err != nil {
		return err
	}
	canvas := "image"
	var body []string
	for k, d := range on {
		d = withDefaults(d, job)
		refine := p.refineFunc(d, pc)
		dilate := p.dilateFunc(d.Dilate)
		det, found, sel, masks, regions, out := p.name("detector"), p.name("found"), p.name("selected"), p.name("masks"), p.name("regions"), p.name("image")
		body = append(body,
			fmt.Sprintf("%s = load_detector(%s)", det, quote(d.Detector)),
			fmt.Sprintf("%s = detections::detect(%s, %s, confidence = %s)", found, det, canvas, num(d.Confidence)),
			fmt.Sprintf("%s = detections::filter(%s, %s, top_k = %d)", sel, canvas, found, d.MaxObjects),
		)
		if dilate != "" {
			body = append(body, fmt.Sprintf("%s = map(detections::box_masks(%s, %s), process = %s)", masks, canvas, sel, dilate))
		} else {
			body = append(body, fmt.Sprintf("%s = detections::box_masks(%s, %s)", masks, canvas, sel))
		}
		body = append(body,
			fmt.Sprintf("%s = regions::plan_mask_crops(%s, aspect = [%d, %d], padding = %d)", regions, masks, d.Size, d.Size, d.Padding),
			fmt.Sprintf("%s = fold(%s, %s, process = %s, model = model, text = text, vae = vae, seed = seed + %d, rng_type = rng_type)",
				out, regions, canvas, refine, 1000*(k+1)),
		)
		canvas = out
	}
	p.insert(pc.dec.line+1, body...)
	i, line := p.find("return {image = image")
	if i < 0 {
		return errors.New("detailers: the program doesn't return its image")
	}
	p.lines[i] = "    " + strings.Replace(line, "image = image", "image = "+canvas, 1)
	return nil
}

func withDefaults(d engine.Detailer, job engine.Params) engine.Detailer {
	if d.Prompt == "" {
		d.Prompt = job.Prompt
	}
	if d.NegativePrompt == "" {
		d.NegativePrompt = job.NegativePrompt
	}
	if d.Strength <= 0 {
		d.Strength = engine.DetailStrength
	}
	if d.Steps <= 0 {
		d.Steps = job.SampleSteps
	}
	if d.CFGScale <= 0 {
		d.CFGScale = job.CFGScale
	}
	if d.SampleMethod == "" {
		d.SampleMethod = job.SampleMethod
	}
	if d.Scheduler == "" {
		d.Scheduler = job.Scheduler
	}
	if d.Scheduler == "" || d.Scheduler == "default" || engine.SigmaPresets[d.Scheduler] != nil {
		d.Scheduler = "discrete"
	}
	if d.Confidence <= 0 {
		d.Confidence = engine.DetailConfidence
	}
	if d.MaxObjects < 0 {
		d.MaxObjects = 0
	} else if d.MaxObjects == 0 {
		d.MaxObjects = engine.DetailMaxObjects
	}
	if d.Size <= 0 {
		d.Size = engine.DetailSize
	}
	if d.Padding <= 0 {
		d.Padding = engine.DetailPadding
	}
	if d.Dilate == 0 {
		d.Dilate = engine.DetailDilate
	}
	if d.Blur <= 0 {
		d.Blur = engine.DetailBlur
	}
	return d
}

// dilateFunc grows a mask by n pixels with a max pool, anchored as
// ADetailer does; "" when n is 0 or less.
func (p *Program) dilateFunc(n int) string {
	if n <= 0 {
		return ""
	}
	name := p.name("dilate")
	before, after := n/2, n-1-n/2
	p.funcs = append(p.funcs, fmt.Sprintf(`fn %s(mask) {
    return tensor::max_pool2d(mask, kernel = [%d, %d], axes = [1, 2], padding_before = [%d, %d], padding_after = [%d, %d], pad_value = 0)
}
`, name, n, n, before, before, after, after))
	return name
}

// refineFunc writes the function that repaints one region: crop, encode,
// sample with a latent mask at the pass's strength, decode and blend the
// patch back with a feathered mask. It follows sd.cpp's ADetailer example
// (docs/dgl/adetailer), with the model-specific calls taken from the
// program.
func (p *Program) refineFunc(d engine.Detailer, pc pieces) string {
	name := p.name("refine")
	from := fromVAE(pc.dec.toVAE)
	negCond := "neg_text"
	zero := ""
	if pc.sdxlZero {
		zero = "    neg_zero = sdxl_zero_text(neg_text)\n"
		negCond = "neg_zero"
	}
	guided := pc.guide.fn + "(pos, neg, scale = " + num(d.CFGScale) + pc.guide.extra + ")"
	radius := int(d.Blur*2.5 + 0.999)
	p.funcs = append(p.funcs, fmt.Sprintf(`fn %[1]s(canvas, region, model, text, vae, seed, rng_type) {
    origin = region.box[:2]
    extent = region.box[2:4]
    channels = tensor::shape(canvas)[0]
    last = channels - 1
    rgb = tensor::index_select(canvas, axis = 0, indices = [0, math::min(1, last), math::min(2, last)])
    image_crop = tensor::crop(rgb, axes = [1, 2], start = origin, size = extent)
    mask_crop = tensor::crop(region.mask, axes = [1, 2], start = origin, size = extent)
    crop = tensor::interpolate(image_crop, size = [%[2]d, %[2]d], axes = [1, 2], mode = "bilinear")
    crop_mask = tensor::interpolate(mask_crop, size = [%[2]d, %[2]d], axes = [1, 2], mode = "nearest_exact")
    pixels = image::to_f32(crop, channels = 3)
    encode_rng = make_rng(rng_type, seed = seed)
    base = %[3]s(vae, vae_encode(vae, pixels, rng = encode_rng%[4]s))
    shape = tensor::shape(base)
    resized_mask = tensor::interpolate(image::to_f32(crop_mask), size = [shape[0], shape[1]], mode = "nearest")
    latent_region = tensor::broadcast_to(resized_mask, [shape[0], shape[1], 1, shape[3]])
    pos_text = encode_prompt(text, %[5]s, width = %[2]d, height = %[2]d%[6]s)
    neg_text = encode_prompt(text, %[7]s, width = %[2]d, height = %[2]d%[8]s)
%[9]s    pos = predictor(model, pos_text%[10]s)
    neg = predictor(%[11]s, %[12]s%[13]s)
    guided = %[14]s
    full = make_sigmas(guided, latent = base, steps = %[15]d, scheduler = %[16]s%[17]s)
    count = tensor::numel(full) - 1
    retained = math::min(math::floor(count * %[18]s) + 1, count)
    sigmas = full[count - retained:]
    rng = make_rng(rng_type, seed = seed)
    start = add_noise(guided, base, tensor::randn_like(base, rng = rng), sigma = sigmas[0])
    denoise_mask = tensor::max_pool2d(latent_region, kernel = [3, 3], padding_before = [1, 1])
    latent = sample(start, sigmas, predict = guided, method = %[19]s, rng = rng, base = base, denoise_mask = denoise_mask%[20]s)
    patch = vae_decode(vae, %[21]s(vae, latent)%[4]s)
    feather = tensor::gaussian_blur(region.mask, sigma = %[22]s, radius = %[23]d, axes = [1, 2])
    background = tensor::crop(rgb, axes = [1, 2], start = origin, size = extent)
    foreground = tensor::interpolate(patch, size = extent, axes = [1, 2], mode = "bilinear")
    weight = tensor::affine(tensor::cast(tensor::crop(feather, axes = [1, 2], start = origin, size = extent), "f32"), scale = 0.00392156862745098)
    blended = tensor::lerp(background, foreground, weight)
    rows = tensor::crop(rgb, axes = [2], start = [origin[1]], size = [extent[1]])
    band = tensor::replace_slice(rows, blended, axis = 1, start = origin[0])
    refined = tensor::replace_slice(rgb, band, axis = 2, start = origin[1])
    alpha = canvas[math::min(3, channels):]
    return tensor::concat([refined, alpha], axis = 0)
}
`, name, d.Size, from, pc.dec.vaeOpts,
		quote(d.Prompt), pc.posPrompt, quote(d.NegativePrompt), pc.negPrompt, zero,
		pc.pos.opts, negModel(pc.neg.model), negCond, pc.neg.opts, guided,
		d.Steps, quote(d.Scheduler), pc.schedule, num(d.Strength), quote(d.SampleMethod), pc.samplerOpts,
		pc.dec.toVAE, num(d.Blur), radius))
	return name
}

// negModel keeps the negative predictor's model when it is the shared one
// (a separate negative model is loaded in main and isn't passed along).
func negModel(m string) string {
	if m == "model" {
		return m
	}
	return "model"
}
