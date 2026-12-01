package comfy

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// Options steer a conversion.
type Options struct {
	// Name of the workflow, for the manifest's name and id.
	Name string
	// ModelsDirs are models folders (ComfyUI's layout) to find files in;
	// the first is where missing files are expected.
	ModelsDirs []string
	// Backend is "sdcpp" (default) or "torch".
	Backend string
}

// Result is the manifest and what the conversion couldn't carry over or
// had to approximate.
type Result struct {
	Manifest *manifest.Manifest
	Notes    []string
	// Missing are model files that weren't found in the models folders.
	Missing []string
}

// sampling is one sampler node, whichever kind.
type sampling struct {
	node                   *Node
	seed                   int64
	steps                  int
	cfg                    float64
	sampler, scheduler     string
	denoise                float64
	model, pos, neg, latnt *Node
	start, end             int // KSamplerAdvanced start/end steps; end -1 for "to the end"
	addNoise, leftover     bool
}

type converter struct {
	g     *Graph
	opt   Options
	notes []string
	seen  map[string]bool
	files files
}

func (c *converter) note(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !c.seen[msg] {
		c.seen[msg] = true
		c.notes = append(c.notes, msg)
	}
}

// Convert turns the workflow's main image pipeline into a manifest.
func Convert(g *Graph, opt Options) (*Result, error) {
	if opt.Backend == "" {
		opt.Backend = "sdcpp"
	}
	c := &converter{g: g, opt: opt, seen: map[string]bool{}, files: files{roots: opt.ModelsDirs}}
	m, err := c.convert()
	if err != nil {
		return nil, err
	}
	return &Result{Manifest: m, Notes: c.notes, Missing: c.files.missing}, nil
}

// convert reads the workflow from wherever it can start: the saved or
// previewed image, else the last VAE Decode, else the last sampler, else
// just the loaders and prompts. Nothing is required; what's missing keeps
// the model's defaults and is noted.
func (c *converter) convert() (*manifest.Manifest, error) {
	var detailers []*Node
	keepAlpha := false
	var decode *Node
	if out := c.output(); out != nil {
		decode, detailers, keepAlpha = c.imageChain(c.g.Input(out, "images"))
	}
	if decode == nil {
		if decode = c.last("VAEDecode", "VAEDecodeTiled"); decode != nil {
			c.note("no Save Image node shows the result; read from the last VAE Decode")
		}
	}
	var passes []pass
	if decode != nil {
		passes = c.samplers(c.g.Input(decode, "samples"))
	}
	if len(passes) == 0 {
		if s := c.last(samplerTypes...); s != nil {
			c.note("the sampler's result isn't decoded or saved; read from the last sampler")
			passes = c.samplers(s)
		}
	}
	if len(passes) == 0 {
		c.note("the workflow has no sampler: steps, CFG and sampler keep the model's defaults")
	}
	return c.build(passes, detailers, decode, keepAlpha)
}

var samplerTypes = []string{"KSampler", "KSamplerAdvanced", "SamplerCustomAdvanced", "SamplerCustom"}

// imageChain walks a shown image back to its VAE Decode, collecting
// detailers and kept alpha. Nodes it doesn't know are stepped over to the
// nearest decode behind them.
func (c *converter) imageChain(img *Node) (decode *Node, detailers []*Node, keepAlpha bool) {
	for hops := 0; img != nil && hops < 64; hops++ {
		switch img.Type {
		case "VAEDecode", "VAEDecodeTiled":
			return img, detailers, keepAlpha
		case "JoinImageWithAlpha":
			keepAlpha = true
			img = c.g.Input(img, "image")
		case "FaceDetailer":
			detailers = append([]*Node{img}, detailers...)
			img = c.g.Input(img, "image")
		case "ImageUpscaleWithModel", "ImageScale", "ImageScaleBy", "ImageScaleToTotalPixels", "ImageSharpen":
			c.note("%s after decoding isn't carried over: outputs keep the generated size", img.Type)
			img = c.g.Input(img, "image")
		default:
			c.note("%s on the result isn't carried over", img.Type)
			img = c.behind(img, "VAEDecode", "VAEDecodeTiled", "FaceDetailer", "JoinImageWithAlpha")
		}
	}
	return nil, detailers, keepAlpha
}

// behind finds the nearest node of the given types upstream of n.
func (c *converter) behind(n *Node, types ...string) *Node {
	seen := map[string]bool{n.ID: true}
	queue := []*Node{n}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		names := make([]string, 0, len(x.Inputs))
		for k := range x.Inputs {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			src, _ := c.g.Source(x.Inputs[k])
			if src == nil || seen[src.ID] {
				continue
			}
			if contains(types, src.Type) {
				return src
			}
			seen[src.ID] = true
			queue = append(queue, src)
		}
	}
	return nil
}

// last is the node of the given types with the most work behind it.
func (c *converter) last(types ...string) *Node {
	var best *Node
	bestN := -1
	for _, n := range c.g.OfType(types...) {
		if u := c.g.Upstream(n); u > bestN {
			best, bestN = n, u
		}
	}
	return best
}

// output picks the Save Image (or Preview Image) node with the most work
// behind it whose image is decoded from a sampler.
func (c *converter) output() *Node {
	for _, types := range [][]string{{"SaveImage", "SaveImageAdvanced", "Image Save"}, {"PreviewImage"}} {
		var best *Node
		bestN := -1
		for _, n := range c.g.OfType(types...) {
			if !c.decodes(c.g.Input(n, "images")) {
				continue
			}
			if u := c.g.Upstream(n); u > bestN {
				best, bestN = n, u
			}
		}
		if best != nil {
			return best
		}
	}
	return nil
}

// decodes reports an image that is a decoded latent, possibly after
// detailers and other image steps.
func (c *converter) decodes(img *Node) bool {
	for hops := 0; img != nil && hops < 32; hops++ {
		switch img.Type {
		case "VAEDecode", "VAEDecodeTiled":
			return true
		case "JoinImageWithAlpha", "FaceDetailer", "ImageUpscaleWithModel", "ImageScale", "ImageScaleBy", "ImageScaleToTotalPixels", "ImageSharpen":
			img = c.g.Input(img, "image")
		default:
			return false
		}
	}
	return false
}

// pass is a sampler and how its input latent was made from the previous
// pass's output.
type pass struct {
	s       sampling
	upscale *Node // LatentUpscale(By), or ImageUpscaleWithModel / ImageScale(By) between passes
}

// samplers walks the latent chain back from the decoded latent: the last
// pass first in the walk, returned first-to-last.
func (c *converter) samplers(lat *Node) []pass {
	var out []pass
	// between records an upscale on the way from an earlier pass's output
	// to the pass found last (out[0]), which it belongs to.
	between := func(up *Node) {
		if len(out) > 0 && out[0].upscale == nil {
			out[0].upscale = up
		}
	}
	for lat != nil {
		switch lat.Type {
		case "KSampler", "KSamplerAdvanced", "SamplerCustomAdvanced", "SamplerCustom":
			s := c.sampling(lat)
			out = append([]pass{{s: s}}, out...)
			lat = s.latnt
		case "LatentUpscale", "LatentUpscaleBy":
			between(lat)
			lat = c.g.Input(lat, "samples")
		case "VAEEncode", "VAEEncodeTiled":
			prev, up := c.imageFromSampler(c.g.Input(lat, "pixels"))
			if prev == nil {
				lat = nil // the first pass's own input image
				break
			}
			if up != nil {
				between(up)
			}
			lat = c.g.Input(prev, "samples")
		default:
			lat = nil
		}
	}
	return out
}

// imageFromSampler finds, behind an image, a VAEDecode of an earlier
// pass, and the upscale between them. nil when the image is a loaded one.
func (c *converter) imageFromSampler(img *Node) (decode, upscale *Node) {
	for hops := 0; img != nil && hops < 32; hops++ {
		switch img.Type {
		case "VAEDecode", "VAEDecodeTiled":
			return img, upscale
		case "ImageUpscaleWithModel":
			upscale = img
			img = c.g.Input(img, "image")
		case "ImageScale", "ImageScaleBy", "ImageScaleToTotalPixels":
			if upscale == nil {
				upscale = img
			}
			img = c.g.Input(img, "image")
		default:
			return nil, nil
		}
	}
	return nil, nil
}

// sampling reads a sampler node's settings.
func (c *converter) sampling(n *Node) sampling {
	g := c.g
	s := sampling{node: n, denoise: 1, end: -1, addNoise: true}
	switch n.Type {
	case "KSampler":
		s.seed = int64(g.Float(n, "seed", 0))
		s.steps, s.cfg = g.Int(n, "steps", 20), g.Float(n, "cfg", 7)
		s.sampler, s.scheduler = g.String(n, "sampler_name", "euler"), g.String(n, "scheduler", "normal")
		s.denoise = g.Float(n, "denoise", 1)
		s.model, s.pos, s.neg, s.latnt = g.Input(n, "model"), g.Input(n, "positive"), g.Input(n, "negative"), g.Input(n, "latent_image")
	case "KSamplerAdvanced":
		s.seed = int64(g.Float(n, "noise_seed", 0))
		s.steps, s.cfg = g.Int(n, "steps", 20), g.Float(n, "cfg", 7)
		s.sampler, s.scheduler = g.String(n, "sampler_name", "euler"), g.String(n, "scheduler", "normal")
		s.start, s.end = g.Int(n, "start_at_step", 0), g.Int(n, "end_at_step", 10000)
		if s.end >= s.steps {
			s.end = -1
		}
		s.addNoise = g.Bool(n, "add_noise", true)
		s.leftover = g.Bool(n, "return_with_leftover_noise", false)
		s.model, s.pos, s.neg, s.latnt = g.Input(n, "model"), g.Input(n, "positive"), g.Input(n, "negative"), g.Input(n, "latent_image")
	default: // SamplerCustomAdvanced, SamplerCustom
		s.latnt = g.Input(n, "latent_image")
		if noise := g.Input(n, "noise"); noise != nil {
			s.seed = int64(g.Float(noise, "noise_seed", 0))
		} else {
			s.seed = int64(g.Float(n, "noise_seed", 0))
		}
		guider := g.Input(n, "guider")
		switch {
		case guider != nil && guider.Type == "CFGGuider":
			s.cfg, s.model, s.pos, s.neg = g.Float(guider, "cfg", 1), g.Input(guider, "model"), g.Input(guider, "positive"), g.Input(guider, "negative")
		case guider != nil && guider.Type == "BasicGuider":
			s.cfg, s.model, s.pos = 1, g.Input(guider, "model"), g.Input(guider, "conditioning")
		case guider == nil:
			s.cfg, s.model, s.pos, s.neg = g.Float(n, "cfg", 1), g.Input(n, "model"), g.Input(n, "positive"), g.Input(n, "negative")
		default:
			c.note("the %s guider is read as plain CFG", guider.Type)
			s.cfg, s.model, s.pos, s.neg = g.Float(guider, "cfg", 1), g.Input(guider, "model"), g.Input(guider, "positive"), g.Input(guider, "negative")
		}
		s.sampler = "euler"
		if sel := g.Input(n, "sampler"); sel != nil && sel.Type == "KSamplerSelect" {
			s.sampler = g.String(sel, "sampler_name", "euler")
		} else if sel != nil {
			c.note("the %s sampler node is replaced by euler", sel.Type)
		}
		s.scheduler, s.steps = "normal", 20
		if sig := g.Input(n, "sigmas"); sig != nil && sig.Type == "BasicScheduler" {
			s.scheduler, s.steps, s.denoise = g.String(sig, "scheduler", "normal"), g.Int(sig, "steps", 20), g.Float(sig, "denoise", 1)
		} else if sig != nil {
			c.note("the %s schedule is replaced by the normal scheduler", sig.Type)
		}
	}
	return s
}

// --- building the manifest ---

type modelInfo struct {
	checkpoint, diffusion string // file paths
	name                  string // the model's ComfyUI name, with its subfolders
	flowShift             float64
	loras                 []loraInfo
	ggufTE                bool
}

type loraInfo struct {
	name, path     string
	strength, clip float64
	clipSet        bool
}

type condInfo struct {
	text      string
	guidance  float64
	reference bool // ReferenceLatent / TextEncodeQwenImageEdit
	qwenEdit  bool
	minimax   bool
	clip      *Node
	images    []*Node
	zero      bool
}

func (c *converter) build(passes []pass, detailers []*Node, decode *Node, keepAlpha bool) (*manifest.Manifest, error) {
	var base sampling
	if len(passes) > 0 {
		base = passes[0].s
	}
	if base.model == nil {
		base.model = c.last(modelTypes...)
	}
	if base.pos == nil {
		base.pos, base.neg = c.prompts()
	}
	if base.latnt == nil {
		base.latnt = c.last(latentTypes...)
	}
	mi := c.model(base.model)
	pos := c.cond(base.pos)
	neg := condInfo{}
	if base.neg != nil {
		neg = c.cond(base.neg)
		if base.neg == base.pos {
			// One node encoding both prompts (TextEncodeQwenImage21).
			neg.text = c.g.String(base.neg, "negative_prompt", "")
		}
	}
	clip := pos.clip
	if clip == nil {
		clip = c.last(clipTypes...)
	}
	textEncoders, clipSkip, checkpointTE := c.textEncoders(clip)
	if mi.checkpoint == "" && mi.diffusion == "" {
		c.note("the workflow loads no model: set the model file in the editor")
	}
	arch := c.architecture(mi, pos, textEncoders, checkpointTE)
	m := manifest.Template(arch)
	if m == nil {
		return nil, fmt.Errorf("no template for %s", arch)
	}
	cap, _ := engine.Lookup(arch)
	m.Backend = c.opt.Backend
	if m.Backend == "sdcpp" {
		m.Backend = ""
	}
	name := c.opt.Name
	if name == "" {
		name = "ComfyUI workflow"
	}
	m.Name, m.ID = name, slug(name)
	m.Description = "Imported from a ComfyUI workflow"

	// Components.
	m.Components = manifest.Components{}
	switch {
	case mi.checkpoint != "":
		m.Components.Model = &manifest.Component{Path: manifest.File(mi.checkpoint)}
	case mi.diffusion != "":
		m.Components.DiffusionModel = &manifest.Component{Path: manifest.File(mi.diffusion)}
	case cap.SingleFile:
		m.Components.Model = &manifest.Component{Path: manifest.File("")}
	default:
		m.Components.DiffusionModel = &manifest.Component{Path: manifest.File("")}
	}
	vaeNode := c.g.Input(decode, "vae")
	if vaeNode == nil {
		vaeNode = c.last("VAELoader")
	}
	if vae := c.vae(vaeNode); vae != "" {
		m.Components.VAE = manifest.One(manifest.Component{Path: manifest.File(vae)})
	}
	for role, path := range textEncoders {
		if cap.HasRole(role) {
			m.Components.TextEncoders = append(m.Components.TextEncoders, manifest.TextEncoder{Role: role, Path: manifest.File(path)})
		} else {
			c.note("text encoder %s isn't used by %s", filepath.Base(path), cap.Label)
		}
	}
	sort.Slice(m.Components.TextEncoders, func(i, j int) bool { return m.Components.TextEncoders[i].Role < m.Components.TextEncoders[j].Role })
	for _, l := range mi.loras {
		ml := manifest.LoRA{ID: slug(strings.TrimSuffix(filepath.Base(l.name), filepath.Ext(l.name))), Name: strings.TrimSuffix(filepath.Base(l.name), filepath.Ext(l.name)),
			Path: l.path, EnabledByDefault: true}
		s := l.strength
		ml.DefaultStrength = &s
		if l.clipSet && l.clip != l.strength {
			cs := l.clip
			ml.ClipStrength = &cs
		}
		m.Components.LoRAs = append(m.Components.LoRAs, ml)
	}

	// Values the form starts with, and what's fixed.
	defaults := map[string]any{}
	fixed := map[string]any{}
	var smp, sch string
	if len(passes) > 0 {
		var n string
		if smp, n = sampler(base.sampler, c.opt.Backend); n != "" {
			c.note("%s", n)
		}
		if sch, n = scheduler(base.scheduler, c.opt.Backend); n != "" {
			c.note("%s", n)
		}
	}
	defaults["prompt"] = pos.text
	defaults["negative"] = neg.text
	if len(passes) > 0 {
		defaults["steps"] = float64(base.steps)
		defaults["cfg"] = base.cfg
		defaults["sampler"] = smp
		defaults["scheduler"] = sch
	}
	if pos.guidance > 0 {
		defaults["guidance"] = pos.guidance
	}
	if mi.flowShift > 0 {
		fixed["flow_shift"] = mi.flowShift
	}
	if clipSkip != 0 && cap.HasBind("clip_skip") {
		fixed["clip_skip"] = float64(clipSkip)
	}
	if pos.minimax {
		c.note("the prompt comes from MiniMax's prompt enhancer in the workflow; enter it in the form")
	}
	width, height, batch, initImage, mask := c.latentSource(base.latnt, &pos)
	if width > 0 && height > 0 {
		defaults["size"] = fmt.Sprintf("%dx%d", width, height)
	}
	if batch > 1 {
		defaults["batch_count"] = float64(batch)
	}
	if initImage != nil && !pos.reference && len(passes) > 0 {
		defaults["strength"] = base.denoise
		m.Tasks = []string{"edit"}
		if mask {
			m.Tasks = []string{"inpaint"}
		}
	}
	if pos.reference && base.denoise < 1 {
		c.note("denoise %.2g on an edit model isn't carried over", base.denoise)
	}

	// Stages and further passes.
	if len(passes) > 0 {
		c.passes(m, passes, defaults, fixed)
	}

	// Detailers.
	for i, d := range detailers {
		c.detailer(m, i, d, pos.text, neg.text)
	}
	if keepAlpha {
		m.Output = &manifest.Output{KeepAlpha: true}
	}

	c.applyDefaults(m, defaults)
	if initImage == nil && !pos.reference {
		c.dropImageInputs(m)
	}
	if len(fixed) > 0 {
		if m.Fixed == nil {
			m.Fixed = map[string]any{}
		}
		for k, v := range fixed {
			m.Fixed[k] = v
			c.dropBound(m, k)
		}
	}
	if pos.qwenEdit && len(pos.images) > 1 {
		c.note("the workflow passes %d reference images; the form takes them as one multi-image input", len(pos.images))
	}
	return m, nil
}

// model walks the model input back to its loader.
func (c *converter) model(n *Node) modelInfo {
	var mi modelInfo
	g := c.g
	for hops := 0; n != nil && hops < 64; hops++ {
		switch n.Type {
		case "CheckpointLoaderSimple", "CheckpointLoader", "CheckpointLoaderNF4":
			mi.name = g.String(n, "ckpt_name", "")
			mi.checkpoint = c.files.find("checkpoint", mi.name)
			return mi
		case "UNETLoader", "UnetLoaderGGUF", "UnetLoaderGGUFAdvanced", "UNETLoaderMultiGPU":
			mi.name = g.String(n, "unet_name", "")
			mi.diffusion = c.files.find("diffusion", mi.name)
			return mi
		case "ModelSamplingAuraFlow", "ModelSamplingSD3":
			if mi.flowShift == 0 {
				mi.flowShift = math.Round(g.Float(n, "shift", 0)*1000) / 1000
			}
		case "LoraLoader", "LoraLoader|pysssss", "LoraLoaderModelOnly":
			name := g.String(n, "lora_name", "")
			l := loraInfo{name: name, path: c.files.find("lora", name), strength: g.Float(n, "strength_model", 1)}
			if n.Type != "LoraLoaderModelOnly" {
				l.clip, l.clipSet = g.Float(n, "strength_clip", l.strength), true
			}
			if l.strength != 0 || l.clip != 0 {
				mi.loras = append([]loraInfo{l}, mi.loras...)
			}
		case "Power Lora Loader (rgthree)":
			var rows []loraInfo
			for k := 1; ; k++ {
				row, ok := n.Inputs[fmt.Sprintf("lora_%d", k)].(map[string]any)
				if !ok {
					break
				}
				if on, _ := row["on"].(bool); !on {
					continue
				}
				name := fmt.Sprint(row["lora"])
				l := loraInfo{name: name, path: c.files.find("lora", name), strength: num(row["strength"], 1)}
				if v, ok := row["strengthTwo"]; ok && v != nil {
					l.clip, l.clipSet = num(v, l.strength), true
				}
				rows = append(rows, l)
			}
			mi.loras = append(rows, mi.loras...)
		case "CFGNorm", "PathchSageAttentionKJ", "PatchSageAttentionKJ", "ModelPatchTorchSettings", "TorchCompileModel", "DifferentialDiffusion":
			c.note("%s isn't carried over", n.Type)
		default:
			c.note("the model passes through %s, which isn't carried over", n.Type)
		}
		n = g.Input(n, "model")
	}
	return mi
}

func num(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	}
	return def
}

// cond reads a conditioning chain back to its text encoding.
func (c *converter) cond(n *Node) condInfo {
	var ci condInfo
	g := c.g
	for hops := 0; n != nil && hops < 64; hops++ {
		switch n.Type {
		case "CLIPTextEncode":
			ci.text, ci.clip = g.String(n, "text", ""), g.Input(n, "clip")
			if ci.text == "" && g.Input(n, "text") != nil {
				c.note("a prompt comes from a %s node; its text isn't known until the workflow runs", g.Input(n, "text").Type)
			}
			return ci
		case "CLIPTextEncodeSDXL", "CLIPTextEncodeFlux":
			ci.text, ci.clip = g.String(n, "text_g", g.String(n, "t5xxl", g.String(n, "text", ""))), g.Input(n, "clip")
			if n.Type == "CLIPTextEncodeFlux" {
				ci.guidance = g.Float(n, "guidance", 0)
			}
			return ci
		case "TextEncodeQwenImageEdit", "TextEncodeQwenImageEditPlus":
			ci.text, ci.clip, ci.reference, ci.qwenEdit = g.String(n, "prompt", ""), g.Input(n, "clip"), true, true
			for _, k := range []string{"image", "image1", "image2", "image3"} {
				if img := g.Input(n, k); img != nil {
					ci.images = append(ci.images, img)
				}
			}
			return ci
		case "MiniMaxH3ImageConditioning":
			ci.clip, ci.minimax = g.Input(n, "clip"), true
			ci.text = g.String(n, "prompt", "")
			return ci
		case "FluxGuidance":
			if ci.guidance == 0 {
				ci.guidance = g.Float(n, "guidance", 0)
			}
			n = g.Input(n, "conditioning")
		case "ReferenceLatent":
			ci.reference = true
			n = g.Input(n, "conditioning")
		case "ConditioningZeroOut":
			ci.zero = true
			inner := c.cond(g.Input(n, "conditioning"))
			inner.text, inner.zero = "", true
			return inner
		case "ConditioningCombine", "ConditioningConcat":
			c.note("%s: only its first conditioning is used", n.Type)
			first := g.Input(n, "conditioning_1")
			if first == nil {
				first = g.Input(n, "conditioning_to")
			}
			n = first
		case "ConditioningSetTimestepRange", "ConditioningSetArea", "ConditioningSetAreaPercentage", "ConditioningSetMask":
			c.note("%s isn't carried over", n.Type)
			n = g.Input(n, "conditioning")
		default:
			if clip := g.Input(n, "clip"); clip != nil {
				// A model's own text encode node (TextEncodeQwenImage21 …).
				ci.clip = clip
				for _, k := range []string{"prompt", "text", "positive_prompt"} {
					if t := g.String(n, k, ""); t != "" {
						ci.text = t
						break
					}
				}
				if ci.text == "" && (g.Input(n, "prompt") != nil || g.Input(n, "text") != nil) {
					c.note("a prompt comes from another node; its text isn't known until the workflow runs")
				}
				return ci
			}
			c.note("the conditioning passes through %s, which isn't carried over", n.Type)
			next := g.Input(n, "conditioning")
			if next == nil {
				next = g.Input(n, "positive")
			}
			n = next
		}
	}
	return ci
}

// textEncoders finds the text encoder files behind a CLIP input, by role;
// checkpointTE reports encoders that come from the checkpoint.
func (c *converter) textEncoders(n *Node) (map[string]string, int, bool) {
	out := map[string]string{}
	clipSkip := 0
	g := c.g
	for hops := 0; n != nil && hops < 64; hops++ {
		switch n.Type {
		case "CLIPSetLastLayer":
			if v := g.Int(n, "stop_at_clip_layer", -1); v < -1 {
				clipSkip = -v
			}
		case "LoraLoader", "LoraLoader|pysssss", "Power Lora Loader (rgthree)":
		case "CheckpointLoaderSimple", "CheckpointLoader", "CheckpointLoaderNF4":
			return out, clipSkip, true
		case "CLIPLoader", "CLIPLoaderGGUF":
			name := g.String(n, "clip_name", "")
			out[roleOf(name, g.String(n, "type", ""), 0)] = c.files.find("text_encoder", name)
			return out, clipSkip, false
		case "DualCLIPLoader", "DualCLIPLoaderGGUF", "TripleCLIPLoader", "TripleCLIPLoaderGGUF", "QuadrupleCLIPLoader":
			typ := g.String(n, "type", "")
			for i := 1; i <= 4; i++ {
				name := g.String(n, fmt.Sprintf("clip_name%d", i), "")
				if name != "" {
					out[roleOf(name, typ, i)] = c.files.find("text_encoder", name)
				}
			}
			return out, clipSkip, false
		default:
			c.note("the text encoder passes through %s, which isn't carried over", n.Type)
		}
		n = g.Input(n, "clip")
	}
	return out, clipSkip, false
}

// roleOf names a text encoder file's role from its name and the loader's
// type.
func roleOf(name, typ string, slot int) string {
	l := strings.ToLower(filepath.Base(name))
	switch {
	case strings.Contains(l, "t5"):
		return "t5xxl"
	case strings.Contains(l, "clip_g") || strings.Contains(l, "clip-g") || strings.Contains(l, "bigg"):
		return "clip_g"
	case strings.Contains(l, "clip_l") || strings.Contains(l, "clip-l"):
		return "clip_l"
	case strings.Contains(l, "qwen") || strings.Contains(l, "llm") || strings.Contains(l, "mistral") || strings.Contains(l, "gemma") || typ == "qwen_image" || typ == "minimax":
		return "llm"
	}
	if typ == "sdxl" {
		return map[int]string{1: "clip_l", 2: "clip_g"}[slot]
	}
	if slot == 1 {
		return "clip_l"
	}
	return "llm"
}

// architecture decides the model family from the loaders and conditioning.
func (c *converter) architecture(mi modelInfo, pos condInfo, te map[string]string, checkpointTE bool) string {
	switch {
	case pos.minimax:
		return "minimax-h3-image"
	case pos.qwenEdit:
		return "qwen-image-edit"
	}
	if p := te["llm"]; p != "" {
		l := strings.ToLower(filepath.Base(p) + " " + filepath.Base(mi.diffusion))
		switch {
		case strings.Contains(l, "minimax"):
			return "minimax-h3-image"
		case strings.Contains(l, "edit"):
			return "qwen-image-edit"
		case strings.Contains(l, "qwen"):
			return "qwen-image"
		}
		c.note("the text encoder %s isn't one Crucible knows; the architecture is a guess (Qwen-Image): check it in the editor", filepath.Base(p))
		return "qwen-image"
	}
	if te["t5xxl"] != "" && te["clip_g"] != "" {
		return "sd3"
	}
	if te["t5xxl"] != "" {
		if pos.reference || strings.Contains(strings.ToLower(mi.diffusion), "kontext") {
			return "flux-kontext"
		}
		return "flux-dev"
	}
	if te["clip_g"] != "" {
		return "sdxl"
	}
	file := mi.checkpoint + mi.diffusion
	if arch := c.headerArch(file); arch != "" {
		return arch
	}
	l := strings.ToLower(mi.name)
	for _, k := range []string{"xl", "pony", "illustrious", "noob", "animagine", "juggernaut"} {
		if strings.Contains(l, k) {
			return "sdxl"
		}
	}
	if strings.Contains(l, "sd3") {
		return "sd3"
	}
	if strings.Contains(l, "flux") {
		return "flux-dev"
	}
	if checkpointTE {
		c.note("%s is assumed to be Stable Diffusion 1.x; change the architecture if it's SDXL", filepath.Base(file))
		return "sd1"
	}
	if mi.diffusion != "" {
		c.note("couldn't tell the model's architecture; it's a guess (Flux): check it in the editor")
		return "flux-dev"
	}
	c.note("couldn't tell the model's architecture; it's a guess (SDXL): check it in the editor")
	return "sdxl"
}

// headerArch reads a local checkpoint's tensor names to tell SD 1.x from
// SDXL; "" when the file isn't there or can't be told.
func (c *converter) headerArch(path string) string {
	if !c.files.exists(path) {
		return ""
	}
	for _, arch := range []string{"sdxl", "sd1", "sd3"} {
		cap, _ := engine.Lookup(arch)
		if msg := manifest.CheckHeader(path, "model", cap); msg == "" && len(cap.HeaderSignature) > 0 {
			return arch
		}
	}
	return ""
}

func (c *converter) vae(n *Node) string {
	for hops := 0; n != nil && hops < 16; hops++ {
		switch n.Type {
		case "VAELoader":
			return c.files.find("vae", c.g.String(n, "vae_name", ""))
		case "CheckpointLoaderSimple", "CheckpointLoader", "CheckpointLoaderNF4":
			return ""
		}
		n = c.g.Input(n, "vae")
	}
	return ""
}

// latentSource reads the first pass's input latent: an empty latent's
// size, or the image (and mask) it encodes.
func (c *converter) latentSource(n *Node, pos *condInfo) (w, h, batch int, img *Node, mask bool) {
	g := c.g
	switch {
	case n == nil:
		return
	case strings.HasPrefix(n.Type, "Empty") && strings.Contains(n.Type, "Latent"):
		return g.Int(n, "width", 1024), g.Int(n, "height", 1024), g.Int(n, "batch_size", 1), nil, false
	case n.Type == "MiniMaxH3ImageConditioning":
		return g.Int(n, "width", 1024), g.Int(n, "height", 1024), 1, nil, false
	case n.Type == "VAEEncode" || n.Type == "VAEEncodeTiled":
		return 0, 0, 1, c.loadedImage(g.Input(n, "pixels")), false
	case n.Type == "VAEEncodeForInpaint":
		return 0, 0, 1, c.loadedImage(g.Input(n, "pixels")), true
	case n.Type == "SetLatentNoiseMask":
		w, h, batch, img, _ = c.latentSource(g.Input(n, "samples"), pos)
		return w, h, batch, img, true
	}
	c.note("the first pass starts from a %s latent, read as an empty one", n.Type)
	return 0, 0, 1, nil, false
}

// loadedImage follows an image back to its Load Image node.
func (c *converter) loadedImage(n *Node) *Node {
	for hops := 0; n != nil && hops < 16; hops++ {
		switch n.Type {
		case "LoadImage", "LoadImageMask", "Image Load":
			return n
		case "SplitImageWithAlpha":
		case "ImageScale", "ImageScaleBy", "ImageScaleToTotalPixels", "FluxKontextImageScale", "ImageStitch":
			c.note("%s on the input image isn't carried over; Crucible sizes inputs itself", n.Type)
		default:
			c.note("the input image passes through %s, which isn't carried over", n.Type)
		}
		next := c.g.Input(n, "image")
		if next == nil {
			next = c.g.Input(n, "image1")
		}
		n = next
	}
	return nil
}

// passes adds stages and a highres or refine pass after the first sampler.
func (c *converter) passes(m *manifest.Manifest, passes []pass, defaults, fixed map[string]any) {
	g := c.g
	base := passes[0].s
	var stages []engine.Stage
	i := 1
	// KSamplerAdvanced chains continuing one schedule become stages.
	if base.node.Type == "KSamplerAdvanced" && base.end > 0 {
		stages = append(stages, engine.Stage{UntilStep: base.end})
		for i < len(passes) && passes[i].upscale == nil && passes[i].s.node.Type == "KSamplerAdvanced" && !passes[i].s.addNoise {
			s := passes[i].s
			if c.loaderOf(s.model) != c.loaderOf(base.model) {
				c.note("stage %d uses another model (a refiner); here it runs with the first model", i+1)
			}
			if s.steps != base.steps {
				c.note("stage %d has %d steps where the first has %d; the first's count is used", i+1, s.steps, base.steps)
			}
			smp, n := sampler(s.sampler, c.opt.Backend)
			if n != "" {
				c.note("%s", n)
			}
			st := engine.Stage{UntilStep: s.end}
			if baseSmp, _ := sampler(base.sampler, c.opt.Backend); smp != baseSmp {
				st.SampleMethod = smp
			}
			if s.cfg != base.cfg {
				st.CFGScale = s.cfg
			}
			if st.UntilStep < 0 {
				st.UntilStep = 0
			}
			stages = append(stages, st)
			i++
		}
		if last := len(stages) - 1; last == 0 {
			stages = nil // a single segment that stops early
			c.note("the sampler stops at step %d of %d with noise left; the whole schedule runs here", base.end, base.steps)
		} else {
			stages[last].UntilStep = 0
		}
	}
	if len(stages) > 0 {
		m.Stages = stages
	}
	if i >= len(passes) {
		return
	}
	// The next pass is a highres (or same-size refine) pass.
	p := passes[i]
	s := p.s
	hires := map[string]any{"hires_strength": s.denoise}
	if s.steps != base.steps {
		hires["hires_steps"] = float64(s.steps)
	}
	switch up := p.upscale; {
	case up == nil:
		hires["hires_upscaler"], hires["hires_scale"] = "none", 1.0
	case up.Type == "LatentUpscaleBy":
		hires["hires_upscaler"] = latentUpscalers[g.String(up, "upscale_method", "bilinear")]
		hires["hires_scale"] = g.Float(up, "scale_by", 1.5)
	case up.Type == "LatentUpscale":
		hires["hires_upscaler"] = latentUpscalers[g.String(up, "upscale_method", "bilinear")]
		hires["hires_scale"] = c.scaleTo(defaults, g.Int(up, "width", 0))
	case up.Type == "ImageUpscaleWithModel":
		if loader := g.Input(up, "upscale_model"); loader != nil {
			m.Components.Upscaler = &manifest.Component{Path: manifest.File(c.files.find("upscaler", g.String(loader, "model_name", "")))}
		}
		hires["hires_upscaler"] = "model"
		hires["hires_scale"] = 2.0
		c.note("the upscale model's output size is followed by the highres scale (set to 2); adjust it if the workflow resized afterwards")
	default:
		hires["hires_upscaler"] = "lanczos"
		hires["hires_scale"] = g.Float(up, "scale_by", 2)
	}
	if hires["hires_upscaler"] == "" || hires["hires_upscaler"] == nil {
		hires["hires_upscaler"] = "latent"
	}
	if s.cfg != base.cfg || s.sampler != base.sampler {
		c.note("the highres pass's own CFG (%.3g) and sampler (%s) aren't carried over: it uses the first pass's", s.cfg, s.sampler)
	}
	defaults["hires"] = true
	for k, v := range hires {
		switch k {
		case "hires_scale", "hires_strength", "hires_upscaler":
			defaults[k] = v
		default:
			fixed[k] = v
		}
	}
	if i+1 < len(passes) {
		c.note("%d more sampling passes after the highres pass aren't carried over", len(passes)-i-1)
	}
}

// loaderOf is the loader node at the end of a model chain.
func (c *converter) loaderOf(n *Node) *Node {
	for hops := 0; n != nil && hops < 64; hops++ {
		if c.g.Input(n, "model") == nil {
			return n
		}
		n = c.g.Input(n, "model")
	}
	return n
}

func (c *converter) scaleTo(defaults map[string]any, width int) float64 {
	size, _ := defaults["size"].(string)
	var w, h int
	if _, err := fmt.Sscanf(size, "%dx%d", &w, &h); err != nil || w == 0 || width == 0 {
		return 1.5
	}
	return math.Round(float64(width)/float64(w)*100) / 100
}

// detailer adds a FaceDetailer as a detail pass.
func (c *converter) detailer(m *manifest.Manifest, i int, n *Node, mainPrompt, mainNegative string) {
	g := c.g
	det := g.Input(n, "bbox_detector")
	if det == nil || det.Type != "UltralyticsDetectorProvider" {
		c.note("FaceDetailer %s has no Ultralytics bbox detector; skipped", n.ID)
		return
	}
	model := g.String(det, "model_name", "")
	if strings.HasPrefix(model, "segm/") {
		c.note("%s is a segmentation model; stable-diffusion.cpp's detailer takes bbox models (detection boxes are used)", model)
	}
	id := slug(strings.TrimSuffix(filepath.Base(model), filepath.Ext(model)))
	if _, ok := m.Components.DetectorByID(id); !ok {
		m.Components.Detectors = append(m.Components.Detectors, manifest.Detector{ID: id, Path: c.files.find("detector", model)})
	}
	if g.Input(n, "sam_model_opt") != nil {
		c.note("FaceDetailer's SAM refinement isn't supported: the detail pass uses dilated detection boxes")
	}
	smp, nn := sampler(g.String(n, "sampler_name", "euler"), c.opt.Backend)
	if nn != "" {
		c.note("%s", nn)
	}
	sch, nn := scheduler(g.String(n, "scheduler", "normal"), c.opt.Backend)
	if nn != "" {
		c.note("%s", nn)
	}
	d := manifest.Detailer{
		Detector: id, Label: "Detailer " + fmt.Sprint(i+1),
		Strength: g.Float(n, "denoise", 0.5), Steps: g.Int(n, "steps", 20), CFGScale: g.Float(n, "cfg", 8),
		SampleMethod: smp, Scheduler: sch,
		Confidence: g.Float(n, "bbox_threshold", 0.5), Dilate: g.Int(n, "bbox_dilation", 10),
		Blur: g.Float(n, "feather", 5), Size: snap(g.Float(n, "guide_size", 512)),
		Padding: int(math.Max(0, (g.Float(n, "bbox_crop_factor", 3)-1)*32)),
	}
	if d.Dilate == 0 {
		d.Dilate = -1
	}
	prompt := g.String(n, "wildcard", "")
	if prompt == "" {
		prompt = c.cond(g.Input(n, "positive")).text
	}
	if prompt != mainPrompt {
		d.Prompt = prompt
	}
	if neg := c.cond(g.Input(n, "negative")).text; neg != "" && neg != mainNegative {
		d.NegativePrompt = neg
	}
	if cyc := g.Int(n, "cycle", 1); cyc > 1 {
		c.note("FaceDetailer cycle %d: the detail pass runs once", cyc)
	}
	m.Detailers = append(m.Detailers, d)
	k := len(m.Detailers) - 1
	m.Inputs = append(m.Inputs,
		manifest.Input{ID: fmt.Sprintf("detail_%d", k+1), Type: manifest.TypeBool, Bind: manifest.Bind{fmt.Sprintf("detailers.%d.enabled", k)},
			Label: "Detailer " + fmt.Sprint(k+1) + " (" + id + ")", Default: true},
		manifest.Input{ID: fmt.Sprintf("detail_%d_strength", k+1), Type: manifest.TypeFloat, Bind: manifest.Bind{fmt.Sprintf("detailers.%d.strength", k)},
			Label: "Detail strength", Advanced: true, Min: ptr(0.05), Max: ptr(1.0), Step: 0.01, Default: d.Strength,
			VisibleIf: map[string]any{fmt.Sprintf("detail_%d", k+1): true}},
	)
}

func snap(v float64) int {
	n := int(math.Round(v/64)) * 64
	if n < 256 {
		return 256
	}
	return n
}

func ptr(v float64) *float64 { return &v }

// applyDefaults sets the template inputs' defaults from the workflow,
// adding enum options the template lacks.
func (c *converter) applyDefaults(m *manifest.Manifest, defaults map[string]any) {
	for i := range m.Inputs {
		in := &m.Inputs[i]
		v, ok := defaults[in.ID]
		if !ok {
			continue
		}
		switch in.Type {
		case manifest.TypeEnum, manifest.TypeSize:
			s := fmt.Sprint(v)
			if s == "" {
				continue
			}
			found := false
			for _, o := range in.Options {
				found = found || o.Value == s
			}
			if !found {
				in.Options = append([]manifest.EnumOption{{Value: s}}, in.Options...)
			}
			in.Default = s
		case manifest.TypeInt, manifest.TypeFloat:
			f := num(v, 0)
			if in.Max != nil && f > *in.Max {
				in.Max = ptr(f)
			}
			if in.Min != nil && f < *in.Min {
				in.Min = ptr(f)
			}
			in.Default = f
		default:
			in.Default = v
		}
	}
}

// dropImageInputs removes the init image and its mask from a text-to-image
// form.
func (c *converter) dropImageInputs(m *manifest.Manifest) {
	var keep []manifest.Input
	for _, in := range m.Inputs {
		if in.Type == manifest.TypeImage || in.Type == manifest.TypeMask || in.ID == "strength" {
			continue
		}
		keep = append(keep, in)
	}
	m.Inputs = keep
	m.Tasks = []string{"generate"}
}

// dropBound removes inputs bound to a parameter the manifest fixes.
func (c *converter) dropBound(m *manifest.Manifest, bind string) {
	var keep []manifest.Input
	for _, in := range m.Inputs {
		if in.Bind.First() == bind {
			continue
		}
		keep = append(keep, in)
	}
	m.Inputs = keep
}

// Nodes the fallbacks look for when the workflow's chain doesn't lead to
// them.
var (
	modelTypes = []string{"LoraLoader", "LoraLoader|pysssss", "LoraLoaderModelOnly", "Power Lora Loader (rgthree)",
		"ModelSamplingAuraFlow", "ModelSamplingSD3", "ModelSamplingFlux", "CheckpointLoaderSimple", "CheckpointLoader",
		"CheckpointLoaderNF4", "UNETLoader", "UnetLoaderGGUF", "UnetLoaderGGUFAdvanced"}
	clipTypes = []string{"CLIPSetLastLayer", "CLIPLoader", "CLIPLoaderGGUF", "DualCLIPLoader", "DualCLIPLoaderGGUF",
		"TripleCLIPLoader", "TripleCLIPLoaderGGUF", "QuadrupleCLIPLoader", "CheckpointLoaderSimple", "CheckpointLoader"}
	latentTypes = []string{"EmptyLatentImage", "EmptySD3LatentImage", "EmptyFlux2LatentImage", "VAEEncode", "VAEEncodeForInpaint"}
	promptTypes = []string{"CLIPTextEncode", "TextEncodeQwenImageEdit", "TextEncodeQwenImageEditPlus", "TextEncodeQwenImage21",
		"CLIPTextEncodeSDXL", "CLIPTextEncodeFlux"}
)

// prompts finds the positive and negative text encodings when no sampler
// says which is which: by title ("negative"), else in order.
func (c *converter) prompts() (pos, neg *Node) {
	var rest []*Node
	for _, n := range c.g.OfType(promptTypes...) {
		if strings.Contains(strings.ToLower(n.Title), "neg") && neg == nil {
			neg = n
			continue
		}
		rest = append(rest, n)
	}
	if len(rest) > 0 {
		pos = rest[0]
	}
	if neg == nil && len(rest) > 1 {
		neg = rest[1]
	}
	return pos, neg
}
