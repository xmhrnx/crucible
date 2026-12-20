package main

import (
	"fmt"
	"path/filepath"

	"crucible/internal/engine"
	"crucible/internal/fit"
	"crucible/internal/manifest"
)

func writeVideoPreset(out string, base *manifest.Manifest, t Tier, size string, download int64) (IndexPreset, error) {
	m := manifest.Clone(base)
	m.ID += "-" + t.ID
	m.Name += " · " + t.Label()
	hw := t.Info()
	o := m.EngineOptions
	// Let the runtime move individual phases as needed. Forcing all weights
	// into RAM would rule out GPUs with lots of VRAM and modest system RAM.
	o.OffloadParamsToCPU = false
	h3 := m.Components.AudioVAE != nil
	o.KeepVAEOnCPU = hw.Unified || (h3 && hw.VRAM < 12<<30)
	var encoders int64
	for _, enc := range m.Components.TextEncoders {
		encoders += enc.Download.Size
	}
	o.KeepTextEncoderOnCPU = !hw.Unified && encoders+(1<<30) > hw.VRAM-(600<<20)

	// Prefer the full clip. Shorten it if diffusion would stream each step,
	// or if working buffers leave too little system memory.
	w, h := wh(size)
	var report fit.Report
	var frames int
	lengths := []int{engine.DefaultVideoFrames, 17, 9}
	if h3 {
		lengths = []int{engine.H3Frames, 39, 22}
	}
	for _, frames = range lengths {
		report = fit.CheckClip(m, "", hw, w, h, frames)
		// Keep at least 17 frames unless even that would exceed memory.
		if report.Worst != fit.Error && (frames == lengths[1] || (report.Diffusion <= report.GPU && !hasTightRAM(report))) {
			break
		}
	}
	p := IndexPreset{
		File:    "video/" + base.ID + "/" + t.ID + ".json",
		Verdict: verdict(report), Notes: report.Notes, Size: size, Download: download,
	}
	p.Summary = verdictText[p.Verdict]
	m.Description = fmt.Sprintf("%s · %d frames · Estimated fit — %s. %s", t.Long(), frames, p.Summary, base.Description)
	for i := range m.Inputs {
		input := &m.Inputs[i]
		switch input.Bind.First() {
		case "video_frames":
			input.Default = frames
			p.Options = append(p.Options, fmt.Sprintf("%d frames", frames))
		case "fps":
			p.Options = append(p.Options, fmt.Sprintf("%v fps", input.Default))
		}
	}
	if h3 {
		p.Options = append(p.Options, fmt.Sprintf("%v fps", m.Fixed["fps"]), "stereo audio")
	}
	if o.FlashAttention {
		p.Options = append(p.Options, "flash attention")
	}
	if o.KeepTextEncoderOnCPU {
		p.Options = append(p.Options, "text encoder on CPU")
	}
	if o.KeepVAEOnCPU {
		p.Options = append(p.Options, "VAE on CPU")
	}
	raw, err := manifest.Encode(m)
	if err != nil {
		return p, err
	}
	doc := &manifest.Doc{Path: filepath.Join(out, p.File), Raw: raw}
	doc.Manifest, doc.ParseErr = manifest.Parse(raw)
	if issues := manifest.Validate(doc, false); issues.HasErrors() {
		return p, fmt.Errorf("invalid manifest: %v", issues)
	}
	return p, writeFile(doc.Path, raw)
}

func hasTightRAM(report fit.Report) bool {
	for _, note := range report.Notes {
		if note.Title == "Tight on system memory" {
			return true
		}
	}
	return false
}
