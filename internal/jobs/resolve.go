package jobs

import (
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // decode JPEG inputs
	_ "image/png"  // decode PNG inputs
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp" // decode WebP inputs

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// ImageExts are the file types image inputs accept.
var ImageExts = []string{".png", ".jpg", ".jpeg", ".webp"}

// Resolve builds engine parameters from a manifest, the form values and
// the images of one job. images are the image input's files for this job
// (one file in single and batch mode, several in multi_ref mode).
func Resolve(m *manifest.Manifest, base string, v Values, images []string, seed int64) (engine.Params, error) {
	var p engine.Params
	p.BatchCount = 1
	caps, _ := engine.Lookup(m.Architecture)
	if caps.Audio {
		p.VideoFrames, p.FPS, p.FlowShift = engine.H3Frames, engine.H3FPS, 12
	} else if caps.Video {
		p.VideoFrames, p.FPS = engine.DefaultVideoFrames, engine.DefaultFPS
	}
	if err := resolvePasses(&p, m, base); err != nil {
		return p, err
	}
	for k, val := range m.Fixed {
		if err := setBind(&p, k, val); err != nil {
			return p, fmt.Errorf("fixed %s: %w", k, err)
		}
	}
	for _, in := range m.Inputs {
		if !Visible(in, v) {
			continue
		}
		val := v[in.ID]
		switch in.Type {
		case manifest.TypeVideo, manifest.TypeAudio:
			iv, _ := val.(ImageValue)
			if in.Required && len(iv.Paths) == 0 {
				return p, fmt.Errorf("add files to %s", in.DisplayLabel())
			}
			if len(iv.Paths) > caps.MaxRefs || (in.MaxRefs > 0 && len(iv.Paths) > in.MaxRefs) {
				return p, fmt.Errorf("too many files for %s", in.DisplayLabel())
			}
			switch in.Bind.First() {
			case "ref_videos":
				p.RefVideos = iv.Paths
			case "ref_video_audio":
				p.RefVideoAudio = iv.Paths
			case "ref_audios":
				p.RefAudios = iv.Paths
			}
		case manifest.TypeImage:
			if in.Bind.First() == "end_image" {
				iv, _ := val.(ImageValue)
				if len(iv.Paths) > 1 || (in.Required && len(iv.Paths) == 0) {
					return p, errors.New("select one last frame")
				}
				if len(iv.Paths) > 0 {
					p.EndImage = iv.Paths[0]
				}
				continue
			}
			if len(images) == 0 && in.Required {
				return p, fmt.Errorf("%s needs an image", in.DisplayLabel())
			}
			if in.Bind.First() == "init_image" && len(images) > 0 {
				p.InitImage = images[0]
			} else {
				p.RefImages = images
			}
		case manifest.TypeSize:
			w, h, err := resolveSize(fmt.Sprint(val), in, images, caps.MatchInputPixels)
			if err != nil {
				return p, err
			}
			p.Width, p.Height = w, h
		case manifest.TypeSeed:
			p.Seed = seed
		case manifest.TypeLoRAStack:
			list, _ := val.([]LoRAValue)
			for _, l := range list {
				if l.Enabled {
					p.LoRAs = append(p.LoRAs, engine.LoRA{ID: l.ID, Path: manifest.ResolvePath(base, l.Path), Strength: l.Strength,
						ClipStrength: clipStrength(m, l.ID)})
				}
			}
		case manifest.TypeMask:
			if s, _ := val.(string); s != "" {
				p.Mask = s
			}
		default:
			if in.Required && isEmpty(val) {
				return p, fmt.Errorf("%s is required", in.DisplayLabel())
			}
			if err := setBind(&p, in.Bind.First(), val); err != nil {
				return p, fmt.Errorf("%s: %w", in.DisplayLabel(), err)
			}
		}
	}
	if err := hiresModel(&p, m, base); err != nil {
		return p, err
	}
	if p.Width == 0 || p.Height == 0 {
		p.Width, p.Height = 1024, 1024
	}
	if p.SampleSteps == 0 {
		p.SampleSteps = 20
	}
	if p.SampleMethod == "" {
		p.SampleMethod = "euler"
	}
	if caps.Video {
		if !m.UsesSDCpp() {
			return p, errors.New("video generation requires sdcpp")
		}
		refs := len(p.RefImages)+len(p.RefVideos)+len(p.RefAudios) > 0
		if refs && !slices.Contains(m.Tasks, "ref2vid") {
			return p, errors.New("this checkpoint does not accept references")
		}
		if !refs && p.InitImage == "" && !slices.Contains(m.Tasks, "txt2vid") {
			if slices.Contains(m.Tasks, "ref2vid") {
				return p, errors.New("add at least one reference image, video or audio track")
			}
			return p, errors.New("image-to-video requires a starting image")
		}
		if p.InitImage != "" && !slices.Contains(m.Tasks, "img2vid") {
			return p, errors.New("this video model accepts text only")
		}
		return p, p.ValidateVideo(caps)
	}
	return p, nil
}

// hiresModel fills the highres pass's upscaler model from the manifest's
// upscaler component, and drops a disabled pass.
func hiresModel(p *engine.Params, m *manifest.Manifest, base string) error {
	if p.Hires == nil || !p.Hires.Enabled {
		p.Hires = nil
		return nil
	}
	var files []string
	for _, s := range manifest.Slots(m) {
		if s.Role == "upscaler" {
			files, _ = s.Path.Expand(base)
		}
	}
	switch {
	case len(files) > 0 && (p.Hires.Upscaler == "" || p.Hires.Upscaler == "model"):
		p.Hires.Upscaler, p.Hires.ModelPath = "model", files[0]
	case p.Hires.Upscaler == "model":
		return errors.New("the highres pass is set to upscale with a model, but the manifest has no upscaler model")
	}
	return nil
}

func isEmpty(v any) bool {
	s, ok := v.(string)
	return v == nil || (ok && strings.TrimSpace(s) == "")
}

func setBind(p *engine.Params, name string, v any) error {
	f, isNum := number(v)
	s := fmt.Sprint(v)
	needNum := func() error {
		if !isNum {
			return fmt.Errorf("expected a number, got %v", v)
		}
		return nil
	}
	switch name {
	case "prompt":
		p.Prompt = s
	case "negative_prompt":
		p.NegativePrompt = s
	case "sample_method":
		p.SampleMethod = s
	case "scheduler":
		p.Scheduler = s
	case "sample_steps":
		p.SampleSteps = int(f)
		return needNum()
	case "cfg_scale":
		p.CFGScale = f
		return needNum()
	case "img_cfg_scale":
		p.ImgCFGScale = f
		return needNum()
	case "guidance":
		p.Guidance = f
		return needNum()
	case "video_frames", "fps":
		if !isNum || math.Trunc(f) != f {
			return errors.New("expected an integer")
		}
		if name == "fps" {
			p.FPS = int(f)
		} else {
			p.VideoFrames = int(f)
		}
	case "batch_count":
		p.BatchCount = max(int(f), 1)
		return needNum()
	case "strength":
		p.Strength = f
		return needNum()
	case "clip_skip":
		p.ClipSkip = int(f)
		return needNum()
	case "eta":
		p.Eta = f
		return needNum()
	case "flow_shift":
		p.FlowShift = f
		return needNum()
	case "width":
		p.Width = int(f)
		return needNum()
	case "height":
		p.Height = int(f)
		return needNum()
	case "seed":
		p.Seed = int64(f)
		return needNum()
	case "sigmas":
		sig, err := engine.ParseSigmas(sigmaText(v))
		p.Sigmas = sig
		return err
	case "hires", "hires_upscaler", "hires_scale", "hires_steps", "hires_strength", "hires_sigmas":
		return setHires(p, name, v, f, isNum)
	default:
		if list, i, field, ok := engine.PassBind(name); ok {
			return setPass(p, list, i, field, v, f, isNum)
		}
		return fmt.Errorf("can't set %s here", name)
	}
	return nil
}

// ParseSize reads "WIDTHxHEIGHT".
func ParseSize(s string) (int, int, bool) {
	a, b, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(a))
	h, err2 := strconv.Atoi(strings.TrimSpace(b))
	return w, h, err1 == nil && err2 == nil && w > 0 && h > 0
}

func resolveSize(s string, in manifest.Input, images []string, matchPixels int) (int, int, error) {
	mult := in.MultipleOf
	if mult <= 0 {
		mult = 8
	}
	var w, h int
	if s == "match_input" {
		if len(images) == 0 {
			return 0, 0, errors.New("size is \"match input\" but there is no input image")
		}
		cfg, err := ImageSize(images[0])
		if err != nil {
			return 0, 0, err
		}
		w, h = cfg.X, cfg.Y
		if matchPixels > 0 {
			// Models with a native resolution generate at it, in the
			// input's aspect ratio.
			scale := math.Sqrt(float64(matchPixels) / float64(w*h))
			w, h = int(float64(w)*scale), int(float64(h)*scale)
		} else {
			for w*h > 1600*1600 {
				w, h = w*3/4, h*3/4
			}
		}
	} else {
		var ok bool
		w, h, ok = ParseSize(s)
		if !ok {
			return 0, 0, fmt.Errorf("size %q isn't WIDTHxHEIGHT", s)
		}
	}
	round := func(v int) int { return max(mult, (v+mult/2)/mult*mult) }
	return round(w), round(h), nil
}

// ImageSize reads an image's dimensions without decoding it.
func ImageSize(path string) (image.Point, error) {
	f, err := os.Open(path)
	if err != nil {
		return image.Point{}, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return image.Point{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return image.Pt(cfg.Width, cfg.Height), nil
}

// ExpandImages lists the image files of an image value, sorted by name.
func ExpandImages(iv ImageValue) ([]string, error) {
	if iv.Folder == "" {
		return iv.Paths, nil
	}
	glob := iv.Glob
	if glob == "" {
		glob = "*"
	}
	var out []string
	err := filepath.WalkDir(iv.Folder, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != iv.Folder && !iv.Recursive {
				return filepath.SkipDir
			}
			return nil
		}
		if ok, _ := filepath.Match(glob, d.Name()); ok && IsImage(path) {
			out = append(out, path)
		}
		return nil
	})
	sort.Strings(out)
	return append(append([]string{}, iv.Paths...), out...), err
}

// IsImage reports whether a path has an accepted image extension.
func IsImage(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return slices.Contains(ImageExts, ext)
}
