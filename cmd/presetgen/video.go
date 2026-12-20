package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"

	"crucible/examples"
	"crucible/internal/engine"
	"crucible/internal/manifest"
)

//go:embed video.json
var videoFiles []byte

// Direct links keep the original clip defaults. All tiers share the same
// verified files, so the index only lists those files once per checkpoint.
type IndexVideo struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	File     string                 `json:"file"`
	Download int64                  `json:"download"`
	Size     string                 `json:"size"`
	Options  []string               `json:"options"`
	Files    []IndexFile            `json:"files"`
	Presets  map[string]IndexPreset `json:"presets"`
}

type videoModel struct {
	id, name, template string
	diffusion, vae, t5 string
	llm, vision, audio string
	imageOnly          bool
}

var videoModels = []videoModel{
	{id: "minimax-h3-fl2va", name: "MiniMax H3 · Text or keyframes with audio", template: "minimax-h3-fl2va", diffusion: "h3-fl2va", vae: "h3-video-vae", audio: "h3-audio-vae", llm: "h3-llm"},
	{id: "minimax-h3-ref2va", name: "MiniMax H3 · Media references with audio", template: "minimax-h3-ref2va", diffusion: "h3-ref2va", vae: "h3-video-vae", audio: "h3-audio-vae", llm: "h3-llm"},
	{id: "wan-2.1-t2v", name: "Wan 2.1 · Text to video · 1.3B", template: "wan-2.1-t2v", diffusion: "wan21-t2v", vae: "wan21-vae", t5: "umt5"},
	{id: "wan-2.1-i2v", name: "Wan 2.1 · Image to video · 14B", template: "wan-2.1-t2v", diffusion: "wan21-i2v", vae: "wan21-vae", t5: "umt5", vision: "clip-vision", imageOnly: true},
	{id: "wan-2.2-ti2v", name: "Wan 2.2 · Text or image to video · 5B", template: "wan-2.2-ti2v", diffusion: "wan22-ti2v", vae: "wan22-vae", t5: "umt5"},
	{id: "hunyuan-video-1.5-t2v", name: "HunyuanVideo 1.5 · Text to video · 720p", template: "hunyuan-video-1.5", diffusion: "hunyuan-t2v", vae: "hunyuan-vae", t5: "byt5", llm: "qwen"},
	{id: "hunyuan-video-1.5-i2v", name: "HunyuanVideo 1.5 · Image to video · 720p", template: "hunyuan-video-1.5", diffusion: "hunyuan-i2v", vae: "hunyuan-vae", t5: "byt5", llm: "qwen", imageOnly: true},
}

func writeVideos(out string) ([]IndexVideo, error) {
	var files map[string]*manifest.Download
	if err := json.Unmarshal(videoFiles, &files); err != nil {
		return nil, err
	}
	var videos []IndexVideo
	for _, model := range videoModels {
		m, err := model.build(files)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", model.id, err)
		}
		raw, err := manifest.Encode(m)
		if err != nil {
			return nil, err
		}
		entry := IndexVideo{ID: m.ID, Name: m.Name, File: "video/" + model.id + ".json"}
		for _, input := range m.Inputs {
			switch input.Bind.First() {
			case "width":
				entry.Size = fmt.Sprint(input.Default)
			case "video_frames":
				entry.Options = append(entry.Options, fmt.Sprintf("%v frames", input.Default))
			case "fps":
				entry.Options = append(entry.Options, fmt.Sprintf("%v fps", input.Default))
			}
		}
		if model.audio != "" {
			entry.Options = append(entry.Options, fmt.Sprintf("%v fps", m.Fixed["fps"]), "stereo audio")
		}
		dest := filepath.Join(out, entry.File)
		doc := &manifest.Doc{Path: dest, Raw: raw, Manifest: m}
		if issues := manifest.Validate(doc, false); issues.HasErrors() {
			return nil, fmt.Errorf("%s: %v", model.id, issues)
		}
		for _, slot := range manifest.Slots(m) {
			d := slot.Download
			if d == nil || d.Size <= 0 || d.SHA256 == "" {
				return nil, fmt.Errorf("%s: incomplete download metadata for %s", model.id, slot.Role)
			}
			entry.Download += d.Size
			entry.Files = append(entry.Files, IndexFile{Role: slot.Role, Name: d.FileName(), Size: d.Size, Source: d.URL})
		}
		if err := writeFile(dest, raw); err != nil {
			return nil, err
		}
		entry.Presets = make(map[string]IndexPreset, len(Tiers))
		for _, tier := range Tiers {
			p, err := writeVideoPreset(out, m, tier, entry.Size, entry.Download)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", m.ID, tier.ID, err)
			}
			entry.Presets[tier.ID] = p
		}
		videos = append(videos, entry)
	}
	return videos, nil
}

func (v videoModel) build(files map[string]*manifest.Download) (*manifest.Manifest, error) {
	raw, err := examples.Templates.ReadFile(v.template + ".json")
	if err != nil {
		return nil, err
	}
	m, err := manifest.Parse(raw)
	if err != nil {
		return nil, err
	}
	m.ID, m.Name = v.id, v.name
	m.Components = manifest.Components{
		DiffusionModel: &manifest.Component{Download: files[v.diffusion]},
		VAE:            manifest.One(manifest.Component{Download: files[v.vae]}),
	}
	if v.audio != "" {
		m.Components.AudioVAE = &manifest.Component{Download: files[v.audio]}
	}
	for _, enc := range []struct{ role, key string }{{"llm", v.llm}, {"t5xxl", v.t5}, {"clip_vision", v.vision}} {
		if enc.key != "" {
			m.Components.TextEncoders = append(m.Components.TextEncoders, manifest.TextEncoder{Role: enc.role, Download: files[enc.key]})
		}
	}
	if v.imageOnly {
		m.Tasks = []string{"img2vid"}
		m.Description = "Animate a starting frame. Requires FFmpeg with libx264 on PATH."
		start := manifest.Input{ID: "init", Type: manifest.TypeImage, Bind: manifest.Bind{"init_image"}, Label: "Starting frame", Required: true, Modes: []engine.Mode{engine.ModeSingle, engine.ModeBatch}, DefaultMode: engine.ModeSingle}
		m.Inputs = append([]manifest.Input{start}, m.Inputs...)
	}
	return m, nil
}
