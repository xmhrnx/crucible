package jobs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// ImageOverride is what one batch image changes from the form: its own
// prompt, negative prompt and other input values (input id → value, in
// the form's JSON). Empty prompts keep the form's.
type ImageOverride struct {
	Prompt         string                     `json:"prompt,omitempty"`
	NegativePrompt string                     `json:"negative_prompt,omitempty"`
	Values         map[string]json.RawMessage `json:"values,omitempty"`
}

// IsZero reports whether the override changes nothing.
func (o ImageOverride) IsZero() bool {
	return strings.TrimSpace(o.Prompt) == "" && strings.TrimSpace(o.NegativePrompt) == "" && len(o.Values) == 0
}

// PromptSheet is the per-image prompts file: images in order, each with
// what it changes. Image paths are relative to the file's folder or
// absolute.
type PromptSheet struct {
	Images []SheetImage `json:"images"`
}

// SheetImage is one image of a PromptSheet.
type SheetImage struct {
	Image string `json:"image"`
	ImageOverride
}

// ReadPromptSheet reads a per-image prompts file: {"images": [...]} or a
// bare array of the same entries. It returns the images with absolute
// paths and what each changes.
func ReadPromptSheet(path string) ([]string, map[string]ImageOverride, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var sheet PromptSheet
	if strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
		err = json.Unmarshal(data, &sheet.Images)
	} else {
		err = json.Unmarshal(data, &sheet)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if len(sheet.Images) == 0 {
		return nil, nil, fmt.Errorf("%s lists no images", filepath.Base(path))
	}
	base := filepath.Dir(path)
	var paths, missing []string
	per := map[string]ImageOverride{}
	for i, it := range sheet.Images {
		if strings.TrimSpace(it.Image) == "" {
			return nil, nil, fmt.Errorf("%s: entry %d has no \"image\"", filepath.Base(path), i+1)
		}
		p := manifest.ResolvePath(base, it.Image)
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, it.Image)
			continue
		}
		if !IsImage(p) {
			return nil, nil, fmt.Errorf("%s isn't a PNG, JPEG or WebP image", it.Image)
		}
		if _, dup := per[p]; !dup {
			paths = append(paths, p)
		}
		per[p] = it.ImageOverride
	}
	if len(missing) > 0 {
		more := ""
		if len(missing) > 3 {
			more = fmt.Sprintf(" and %d more", len(missing)-3)
		}
		return nil, nil, fmt.Errorf("%s: images not found: %s%s", filepath.Base(path), strings.Join(missing[:min(3, len(missing))], ", "), more)
	}
	return paths, per, nil
}

// WritePromptSheet saves images and their overrides as a prompts file,
// with paths relative to its folder when they're inside it.
func WritePromptSheet(path string, images []string, per map[string]ImageOverride) error {
	data, err := EncodePromptSheet(filepath.Dir(path), images, per)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// EncodePromptSheet is a prompts file's JSON, with image paths relative to
// base when they're inside it ("" keeps them absolute).
func EncodePromptSheet(base string, images []string, per map[string]ImageOverride) ([]byte, error) {
	sheet := PromptSheet{Images: make([]SheetImage, 0, len(images))}
	for _, img := range images {
		name := filepath.ToSlash(img)
		if base != "" {
			name = manifest.Relativize(base, img)
		}
		sheet.Images = append(sheet.Images, SheetImage{Image: name, ImageOverride: per[img]})
	}
	data, err := json.MarshalIndent(sheet, "", "  ")
	return append(data, '\n'), err
}

// applyOverride returns the values for one batch image: the form's with
// the image's prompt and values put in. Prompts with no input bound to
// them are returned to be set on the parameters directly.
func applyOverride(m *manifest.Manifest, v Values, o ImageOverride) (Values, string, string, error) {
	out := v.Clone()
	for id, raw := range o.Values {
		in, ok := findInput(m, id)
		if !ok {
			return nil, "", "", fmt.Errorf("per-image value %q isn't an input of %s", id, m.Name)
		}
		val, err := decodeValue(m, in, raw)
		if err != nil {
			return nil, "", "", fmt.Errorf("per-image %s: %w", id, err)
		}
		out[id] = val
	}
	var prompt, negative string
	for bind, text := range map[string]string{"prompt": o.Prompt, "negative_prompt": o.NegativePrompt} {
		if strings.TrimSpace(text) == "" {
			continue
		}
		if id := inputBoundTo(m, bind); id != "" {
			out[id] = text
		} else if bind == "prompt" {
			prompt = text
		} else {
			negative = text
		}
	}
	return out, prompt, negative, nil
}

// UsesOwnPrompts reports whether any image of a batch has its own prompt.
// The form's prompt is optional then: images without one are skipped.
func UsesOwnPrompts(iv ImageValue) bool {
	if iv.Mode != engine.ModeBatch {
		return false
	}
	for _, o := range iv.PerImage {
		if strings.TrimSpace(o.Prompt) != "" {
			return true
		}
	}
	return false
}

// FormPrompt is the form's prompt (or the manifest's fixed one), trimmed.
func FormPrompt(m *manifest.Manifest, v Values) string {
	if id := inputBoundTo(m, "prompt"); id != "" {
		s, _ := v[id].(string)
		return strings.TrimSpace(s)
	}
	s, _ := m.Fixed["prompt"].(string)
	return strings.TrimSpace(s)
}

// PromptInput is the id of the form's prompt input, or "".
func PromptInput(m *manifest.Manifest) string { return inputBoundTo(m, "prompt") }

// inputBoundTo is the id of the text input bound to a parameter, or "".
func inputBoundTo(m *manifest.Manifest, bind string) string {
	for _, in := range m.Inputs {
		if in.Type == manifest.TypeText && in.Bind.First() == bind {
			return in.ID
		}
	}
	return ""
}

// BatchImages lists the images a batch image value runs, in order.
func BatchImages(iv ImageValue) ([]string, error) {
	files, err := ExpandImages(iv)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := files[:0:0]
	for _, f := range files {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no images")
	}
	return out, nil
}
