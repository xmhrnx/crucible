package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/gguf"
)

// Validate runs every check: the schema, the rules the schema can't
// express (bind targets per architecture, roles, references between
// inputs) and, with checkFiles, the files on disk and their headers.
func Validate(doc *Doc, checkFiles bool) Issues {
	issues := ValidateSchema(doc.Raw)
	if doc.ParseErr != nil {
		issues.add(Error, "", "%v", doc.ParseErr)
		return issues
	}
	issues = append(issues, Semantic(doc.Manifest)...)
	if checkFiles {
		issues = append(issues, CheckFiles(doc.Manifest, doc.Dir())...)
	}
	return dedupe(issues)
}

// Semantic checks the rules that depend on the capability table.
func Semantic(m *Manifest) Issues {
	var is Issues
	caps, ok := engine.Lookup(m.Architecture)
	if !ok {
		keys := make([]string, 0, len(engine.Capabilities()))
		for _, c := range engine.Capabilities() {
			keys = append(keys, c.Key)
		}
		is.add(Error, "/architecture", "unknown architecture %q; valid: %s", m.Architecture, strings.Join(keys, ", "))
		return is
	}
	for _, task := range m.Tasks {
		if (task == "txt2vid" || task == "img2vid" || task == "ref2vid") != caps.Video || (caps.NativeOnly && !slices.Contains(caps.Tasks, task)) {
			is.add(Error, "/tasks", "%s does not support %s", caps.Label, task)
		}
	}
	if caps.NativeOnly && !m.UsesSDCpp() {
		is.add(Error, "/backend", "%s requires sdcpp", caps.Label)
	}
	if caps.NativeOnly && len(m.Components.VAE.Items) == 0 {
		is.add(Error, "/components/vae", "%s requires a VAE", caps.Label)
	}
	if caps.Video {
		if len(m.Stages) > 0 || len(m.Detailers) > 0 || (m.Output != nil && m.Output.KeepAlpha) {
			is.add(Error, "/architecture", "stages, detailers and keep_alpha require an image model")
		}
	}
	if !caps.SDCpp && m.UsesSDCpp() {
		is.add(Warning, "/backend", "stable-diffusion.cpp can't run %s", caps.Label)
	}
	if m.IsMLX() {
		checkMLX(&is, m)
	}
	checkDistilled(&is, m, caps)
	checkModelArgs(&is, m)
	checkLoRAMode(&is, m)
	checkVisionDup(&is, m)
	checkComponents(&is, m, caps)
	ids := checkInputs(&is, m, caps)
	checkFixed(&is, m, caps)
	checkHiresModel(&is, m)
	if !m.IsMLX() {
		checkPasses(&is, m)
	}
	if len(m.Presets) > 0 {
		// Presets saved from Create can reference automatic sampling fields.
		for _, in := range m.ForGeneration().Inputs {
			ids[in.ID] = in
		}
		checkPresets(&is, m, ids)
	}
	return is
}

// checkDistilled warns when a distilled model's required settings are
// changed or left editable: other values give broken images.
func checkDistilled(is *Issues, m *Manifest, caps engine.Capability) {
	if caps.Audio {
		if fps, ok := m.Fixed["fps"]; ok && fmt.Sprint(fps) != "24" {
			is.add(Error, "/fixed/fps", "MiniMax H3 runs at 24 fps")
		}
		return
	}
	for k, want := range caps.Fixed {
		if got, ok := m.Fixed[k]; ok {
			if fmt.Sprint(got) != fmt.Sprint(want) {
				is.add(Warning, "/fixed/"+k, "%s is distilled for %s = %v; %v gives broken images", caps.Label, k, want, got)
			}
			continue
		}
		for i, in := range m.Inputs {
			for _, b := range in.Bind {
				if b == k {
					if choices := engine.SamplingChoices(m.Backend, b); len(choices) > 0 {
						if def := in.SamplingDefault(choices); def != want {
							is.add(Warning, fmt.Sprintf("/inputs/%d/default", i), "%s was distilled for %s = %v", caps.Label, k, want)
						}
						continue
					}
					is.add(Warning, fmt.Sprintf("/inputs/%d/bind", i), "%s is distilled for %s = %v; fix it in \"fixed\" instead of exposing it", caps.Label, k, want)
				}
			}
		}
	}
}

func checkComponents(is *Issues, m *Manifest, caps engine.Capability) {
	c := m.Components
	mlx := m.IsMLX() // a model folder holds everything; checkMLX checks it
	if c.Model != nil && !caps.SingleFile && !mlx {
		is.add(Error, "/components/model", "%s has no single-file checkpoints; use diffusion_model", caps.Label)
	}
	if c.Model == nil && c.DiffusionModel == nil && !mlx {
		is.add(Error, "/components", "needs model or diffusion_model")
	}
	if a := c.AudioVAE; a != nil {
		if !caps.Audio || a.Optional {
			is.add(Error, "/components/audio_vae", "audio_vae is a required component for audio-video models only")
		}
		checkFileRefs(is, "/components/audio_vae", a.Path, a.Download, a.Variants)
	} else if caps.Audio {
		is.add(Error, "/components/audio_vae", "%s requires an audio VAE", caps.Label)
	}
	if len(c.VAE.Items) > max(caps.VAECount, 1) {
		is.add(Error, "/components/vae", "%s takes %d VAE file(s), got %d", caps.Label, caps.VAECount, len(c.VAE.Items))
	}
	seen := map[string]bool{}
	for i, te := range c.TextEncoders {
		p := fmt.Sprintf("/components/text_encoders/%d/role", i)
		if !caps.HasRole(te.Role) {
			is.add(Error, p, "role %q isn't used by %s; valid: %s", te.Role, caps.Label, strings.Join(caps.TextEncoders, ", "))
		}
		if seen[te.Role] {
			is.add(Error, p, "role %q appears twice", te.Role)
		}
		seen[te.Role] = true
	}
	if c.Model == nil && !mlx {
		for _, r := range caps.RequiredRoles {
			if !seen[r] {
				is.add(Error, "/components/text_encoders", "missing the %s text encoder %s needs", r, caps.Label)
			}
		}
	}
	if c.Model != nil {
		checkFileRefs(is, "/components/model", c.Model.Path, c.Model.Download, c.Model.Variants)
	}
	if c.DiffusionModel != nil {
		checkFileRefs(is, "/components/diffusion_model", c.DiffusionModel.Path, c.DiffusionModel.Download, c.DiffusionModel.Variants)
	}
	for i, v := range c.VAE.Items {
		p := "/components/vae"
		if len(c.VAE.Items) > 1 || c.VAE.array {
			p = fmt.Sprintf("/components/vae/%d", i)
		}
		checkFileRefs(is, p, v.Path, v.Download, v.Variants)
	}
	for i, te := range c.TextEncoders {
		checkFileRefs(is, fmt.Sprintf("/components/text_encoders/%d", i), te.Path, te.Download, te.Variants)
	}
	if c.Upscaler != nil {
		checkFileRefs(is, "/components/upscaler", c.Upscaler.Path, c.Upscaler.Download, c.Upscaler.Variants)
	}
	if c.PreviewDecoder != nil {
		checkFileRefs(is, "/components/preview_decoder", c.PreviewDecoder.Path, c.PreviewDecoder.Download, c.PreviewDecoder.Variants)
	}
	loraIDs := map[string]bool{}
	for i, l := range c.LoRAs {
		lp := PathSpec{}
		if l.Path != "" {
			lp = File(l.Path)
		}
		checkFileRefs(is, fmt.Sprintf("/components/loras/%d", i), lp, l.Download, nil)
		if loraIDs[l.ID] {
			is.add(Error, fmt.Sprintf("/components/loras/%d/id", i), "LoRA id %q is used twice", l.ID)
		}
		loraIDs[l.ID] = true
	}
}

func checkInputs(is *Issues, m *Manifest, caps engine.Capability) map[string]Input {
	ids := map[string]Input{}
	bound := map[string]string{}
	for i, in := range m.Inputs {
		base := fmt.Sprintf("/inputs/%d", i)
		if _, dup := ids[in.ID]; dup {
			is.add(Error, base+"/id", "input id %q is used twice", in.ID)
		}
		ids[in.ID] = in
		for _, b := range in.Bind {
			info, known := engine.LookupBind(b)
			if !known || !caps.HasBind(b) {
				is.add(Error, base+"/bind", "%q isn't a bind target for %s; valid: %s", b, caps.Label, strings.Join(caps.Binds, ", "))
				continue
			}
			if !containsStr(info.Types, in.Type) {
				is.add(Error, base+"/bind", "%q can't be bound by a %s input (use %s)", b, in.Type, strings.Join(info.Types, " or "))
			}
			if other, dup := bound[b]; dup {
				is.add(Error, base+"/bind", "%q is already bound by input %q", b, other)
			}
			bound[b] = in.ID
		}
		if in.Type == TypeSize && len(in.Bind) != 2 {
			is.add(Error, base+"/bind", `a size input binds ["width", "height"]`)
		}
		if in.Min != nil && in.Max != nil && *in.Min > *in.Max {
			is.add(Error, base+"/max", "max is below min")
		}
		for j, mode := range in.Modes {
			if !caps.HasMode(mode) {
				is.add(Warning, fmt.Sprintf("%s/modes/%d", base, j), "%s can't do %s; the mode will be hidden", caps.Label, mode)
			}
		}
		if in.MaxRefs > 0 && caps.MaxRefs > 0 && in.MaxRefs > caps.MaxRefs {
			is.add(Warning, base+"/max_refs", "%s takes at most %d reference images", caps.Label, caps.MaxRefs)
		}
		if in.Type == TypeEnum {
			checkEnum(is, m.Backend, base, in)
		}
		if d, ok := in.Default.(string); ok && d != "" && in.Type == TypeText {
			if msg := badChoice(m.Backend, in.Bind.First(), d); msg != "" {
				is.add(Error, base+"/default", "%s", msg)
			}
		}
	}
	for i, in := range m.Inputs {
		base := fmt.Sprintf("/inputs/%d", i)
		if in.Type == TypeMask {
			if target, ok := ids[in.For]; !ok || target.Type != TypeImage {
				is.add(Error, base+"/for", "%q isn't an image input", in.For)
			}
		}
		for k := range in.VisibleIf {
			if _, ok := ids[k]; !ok {
				is.add(Error, base+"/visible_if", "%q isn't an input id", k)
			}
		}
	}
	return ids
}

func checkEnum(is *Issues, backend, base string, in Input) {
	if choices := engine.SamplingChoices(backend, in.Bind.First()); len(choices) > 0 {
		// A legacy list may include choices from a previously used backend.
		// Only the default is used when building the new form.
		if msg := badChoice(backend, in.Bind.First(), in.SamplingDefault(choices)); msg != "" {
			is.add(Error, base+"/default", "%s", msg)
		}
		return
	}
	for j, o := range in.Options {
		if msg := badChoice(backend, in.Bind.First(), o.Value); msg != "" {
			is.add(Error, fmt.Sprintf("%s/options/%d", base, j), "%s", msg)
		}
	}
}

// badChoice says why a sampler or scheduler name won't run on the
// backend, or returns "".
func badChoice(backend, bind, v string) string {
	if _, _, field, ok := engine.PassBind(bind); ok {
		bind = field
	}
	switch bind {
	case "sample_method", "scheduler":
		valid := engine.SamplingChoices(backend, bind)
		if containsStr(valid, v) {
			return ""
		}
		if backend != "torch" && containsStr(engine.SamplingChoices("torch", bind), v) {
			return fmt.Sprintf("%q is a ComfyUI %s only the PyTorch backend has", v, bindNoun(bind))
		}
		return fmt.Sprintf("%q isn't a known %s; valid: %s", v, bindNoun(bind), strings.Join(valid, ", "))
	case "hires_upscaler":
		if !containsStr(engine.HiresUpscalers, v) {
			return fmt.Sprintf("%q isn't a highres upscaler; valid: %s", v, strings.Join(engine.HiresUpscalers, ", "))
		}
		return ""
	case "sigmas", "hires_sigmas":
		if _, err := engine.ParseSigmas(v); err != nil {
			return err.Error()
		}
		return ""
	default:
		return ""
	}
}

func bindNoun(bind string) string {
	if bind == "sample_method" {
		return "sampler"
	}
	return bind
}

func checkFixed(is *Issues, m *Manifest, caps engine.Capability) {
	for k, v := range m.Fixed {
		if !caps.HasBind(k) {
			is.add(Error, "/fixed/"+k, "%q isn't a bind target for %s", k, caps.Label)
		}
		if list, ok := v.([]any); ok && (k == "sigmas" || k == "hires_sigmas") {
			v = strings.Trim(fmt.Sprint(list), "[]")
		}
		if s, ok := v.(string); ok {
			if msg := badChoice(m.Backend, k, s); msg != "" {
				is.add(Error, "/fixed/"+k, "%s", msg)
			}
		}
		for _, in := range m.Inputs {
			for _, b := range in.Bind {
				if b == k {
					is.add(Error, "/fixed/"+k, "%q is also bound by input %q", k, in.ID)
				}
			}
		}
	}
}

func checkPresets(is *Issues, m *Manifest, ids map[string]Input) {
	names := map[string]bool{}
	for i, p := range m.Presets {
		base := fmt.Sprintf("/presets/%d", i)
		if names[p.Name] {
			is.add(Error, base+"/name", "preset name %q is used twice", p.Name)
		}
		names[p.Name] = true
		for k := range p.Values {
			if _, ok := ids[k]; !ok {
				is.add(Error, base+"/values/"+k, "%q isn't an input id", k)
			}
		}
	}
}

// CheckFiles checks that every component's files exist, are non-empty,
// can be loaded as shards when there are several, and look like the
// architecture says.
func CheckFiles(m *Manifest, base string) Issues {
	var is Issues
	caps, _ := engine.Lookup(m.Architecture)
	for _, slot := range Slots(m) {
		files, err := slot.Path.Expand(base)
		if err != nil {
			is.add(Error, slot.Pointer+"/path", "%v", err)
			continue
		}
		sev := Error
		if slot.Optional {
			sev = Warning
		}
		if len(files) == 0 {
			is.add(sev, slot.Pointer+"/path", "no files match %s", slot.Path.String())
			continue
		}
		if len(files) > 1 && !caps.ShardedWeights {
			is = append(is, Issue{Path: slot.Pointer + "/path", Severity: Error, Fix: "convert_gguf",
				Message: fmt.Sprintf("%d shards, but sharded weights can't be loaded for %s; convert to a single GGUF", len(files), slot.Role)})
		}
		for _, f := range files {
			st, err := os.Stat(f)
			switch {
			case err != nil && slot.Download != nil:
				is = append(is, Issue{Path: slot.Pointer + "/path", Severity: sev, Fix: FixDownload,
					Message: fmt.Sprintf("not downloaded yet: %s%s", filepath.Base(f), sizeNote(slot.Download.Size))})
			case err != nil:
				is.add(sev, slot.Pointer+"/path", "missing file: %s", f)
			case st.IsDir() && m.IsMLX() && (slot.Role == "model" || slot.Role == "diffusion_model"):
				if msg := checkMLXFolder(f); msg != "" {
					is.add(Error, slot.Pointer+"/path", "%s", msg)
				}
			case st.IsDir():
				is.add(Error, slot.Pointer+"/path", "%s is a folder", f)
			case m.IsMLX():
				if slot.Role == "model" || slot.Role == "diffusion_model" {
					is.add(Error, slot.Pointer+"/path", "the MLX backend loads a model folder (as mflux saves it or Hugging Face has it), not the single file %s", filepath.Base(f))
				}
			case st.Size() < 1024:
				is.add(Error, slot.Pointer+"/path", "%s is only %d bytes", f, st.Size())
			default:
				checkQuant(&is, m, slot, f)
				checkLLMFamily(&is, m, slot, f)
				if msg := CheckHeader(f, slot.Role, caps); msg != "" {
					is.add(Warning, slot.Pointer+"/path", "%s", msg)
				}
				if names := comfyOnly(f); len(names) > 0 && m.UsesSDCpp() {
					is = append(is, Issue{Path: slot.Pointer + "/path", Severity: Error, Fix: FixComfyGGUF,
						Message: fmt.Sprintf("stable-diffusion.cpp can't load %s as it is: its %s is stored in the ComfyUI-GGUF layout. Convert makes a copy it can load; the original stays as it is",
							filepath.Base(f), strings.Join(names, ", "))})
				}
			}
		}
	}
	checkVisionTower(&is, m, base)
	return is
}

func dedupe(in Issues) Issues {
	seen := map[string]bool{}
	var out Issues
	for _, i := range in {
		k := i.String()
		if !seen[k] {
			seen[k] = true
			out = append(out, i)
		}
	}
	return out
}

func containsStr(list []string, s string) bool {
	return slices.Contains(list, s)
}

// FixComfyGGUF is the Issue.Fix for a GGUF that needs gguf.Fix.
const FixComfyGGUF = "convert_comfy_gguf"

// FixDownload marks a missing file the manifest says where to download.
const FixDownload = "download"

func sizeNote(n int64) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf(" (%.1f GB)", float64(n)/1e9)
}

// comfyOnly lists the tensors a GGUF stores in ComfyUI-GGUF's own layout.
func comfyOnly(path string) []string {
	if !strings.EqualFold(filepath.Ext(path), ".gguf") {
		return nil
	}
	g, err := gguf.Open(path)
	if err != nil {
		return nil
	}
	return g.NeedsFix()
}

// checkModelArgs flags known model variants that need a stable-diffusion.cpp
// model argument the manifest doesn't pass.
func checkModelArgs(is *Issues, m *Manifest) {
	if m.Architecture != "qwen-image-edit" || m.Components.DiffusionModel == nil {
		return
	}
	name := m.Components.DiffusionModel.Path.String()
	if d := m.Components.DiffusionModel.Download; d != nil {
		name += " " + d.URL
	}
	if !strings.Contains(strings.ToLower(name), "2511") {
		return
	}
	args := ""
	if m.EngineOptions != nil {
		args = m.EngineOptions.ModelArgs
	}
	if !strings.Contains(args, "qwen_image_zero_cond_t=true") {
		is.add(Warning, "/engine_options/model_args", "Qwen Image Edit 2511 needs model_args \"qwen_image_zero_cond_t=true\"; without it edits come out much worse")
	}
}

// checkLoRAMode flags merging LoRAs into quantized weights, which
// stable-diffusion.cpp can't do on the GPU (the app applies them at
// runtime instead).
func checkLoRAMode(is *Issues, m *Manifest) {
	if !m.UsesSDCpp() || m.EngineOptions == nil || m.EngineOptions.LoRAApplyMode != "immediately" {
		return
	}
	for _, c := range []*Component{m.Components.DiffusionModel, m.Components.Model} {
		if c != nil && strings.EqualFold(filepath.Ext(c.Path.String()), ".gguf") {
			is.add(Warning, "/engine_options/lora_apply_mode", "\"immediately\" can't merge LoRAs into quantized GGUF weights on the GPU; they are applied at runtime instead. Use \"auto\"")
			return
		}
	}
}

// checkVisionTower warns when an architecture that reads reference images
// through the text encoder's vision tower gets a GGUF text encoder without
// one and no separate tower (llama.cpp's mmproj file).
func checkVisionTower(is *Issues, m *Manifest, base string) {
	caps, _ := engine.Lookup(m.Architecture)
	if !caps.HasRole("llm_vision") || !m.UsesSDCpp() {
		return
	}
	llmAt := -1
	for i, te := range m.Components.TextEncoders {
		if te.Role == "llm_vision" {
			return
		}
		if te.Role == "llm" {
			llmAt = i
		}
	}
	for _, s := range Slots(m) {
		if s.Role != "llm" {
			continue
		}
		files, _ := s.Path.Expand(base)
		if len(files) != 1 || !strings.EqualFold(filepath.Ext(files[0]), ".gguf") {
			return
		}
		g, err := gguf.Open(files[0])
		if err != nil {
			return
		}
		for _, t := range g.Tensors {
			if strings.HasPrefix(t.Name, "visual.") || strings.HasPrefix(t.Name, "v.") {
				return
			}
		}
		is.add(Warning, fmt.Sprintf("/components/text_encoders/%d/path", llmAt),
			"%s has no vision tower, so reference images can't be read; add its mmproj file as the vision tower (llm_vision)", filepath.Base(files[0]))
	}
}

// checkVisionDup flags a vision tower slot that points at the text encoder
// file itself: the tower is already inside it, so the slot should be empty.
func checkVisionDup(is *Issues, m *Manifest) {
	var llm, vision string
	visionAt := -1
	for i, te := range m.Components.TextEncoders {
		switch te.Role {
		case "llm":
			llm = te.Path.String()
		case "llm_vision":
			vision, visionAt = te.Path.String(), i
		}
	}
	if llm != "" && vision != "" && filepath.Clean(llm) == filepath.Clean(vision) {
		is.add(Warning, fmt.Sprintf("/components/text_encoders/%d/path", visionAt),
			"the vision tower is already inside the text encoder file; leave this empty (it is ignored)")
	}
}

// checkHiresModel flags a highres pass set to upscale with a model when
// the manifest has no upscaler model.
func checkHiresModel(is *Issues, m *Manifest) {
	if m.Components.Upscaler != nil {
		return
	}
	if v, _ := m.Fixed["hires_upscaler"].(string); v == "model" {
		is.add(Error, "/fixed/hires_upscaler", "the highres pass upscales with a model, but components has no upscaler")
	}
	for i, in := range m.Inputs {
		if in.Bind.First() != "hires_upscaler" {
			continue
		}
		for j, o := range in.Options {
			if o.Value == "model" {
				is.add(Error, fmt.Sprintf("/inputs/%d/options/%d", i, j), "\"model\" needs an upscaler model in components")
			}
		}
	}
}
