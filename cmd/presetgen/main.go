// Command presetgen writes the website's ready-made manifests: each model
// in catalog.json for each GPU in tiers.go, with the quantizations and
// engine options that suit that much memory. Each choice is judged by the
// app's own fit estimate (internal/fit) and checked by its validator.
//
//	go run ./cmd/presetgen -out site/presets
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/fit"
	"crucible/internal/manifest"
)

//go:embed catalog.json templates/*.json
var data embed.FS

// File is one downloadable file in the catalog.
type File struct {
	Quant  string `json:"quant"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Source string `json:"source"`
}

// Model is a catalog entry: its files per role, smallest first.
type Model struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Arch       string            `json:"arch"`
	Blurb      string            `json:"blurb"`
	Components map[string][]File `json:"components"`
}

func main() {
	out := flag.String("out", "site/presets", "folder to write the presets and index.json to")
	flag.Parse()
	var cat struct{ Models []Model }
	b, err := data.ReadFile("catalog.json")
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(b, &cat); err != nil {
		log.Fatal(err)
	}
	manifest.SetEnv(manifest.Env{ModelsDir: "/models"})
	if err := writeLocalTemplates(*out); err != nil {
		log.Fatal(err)
	}
	videos, err := writeVideos(*out)
	if err != nil {
		log.Fatal(err)
	}
	idx := Index{Tiers: Tiers, Videos: videos}
	failed := false
	for _, m := range cat.Models {
		entry := IndexModel{ID: m.ID, Name: m.Name, Arch: m.Arch, Blurb: m.Blurb, Presets: map[string]IndexPreset{}}
		for _, t := range Tiers {
			p, err := build(m, t)
			if err != nil {
				log.Printf("%s %s: %v", m.ID, t.ID, err)
				failed = true
				continue
			}
			rel := filepath.Join(m.ID, t.ID+".json")
			if err := writeFile(filepath.Join(*out, rel), p.raw); err != nil {
				log.Fatal(err)
			}
			p.meta.File = filepath.ToSlash(rel)
			entry.Presets[t.ID] = p.meta
		}
		idx.Models = append(idx.Models, entry)
	}
	raw, _ := json.MarshalIndent(idx, "", " ")
	if err := writeFile(filepath.Join(*out, "index.json"), append(raw, '\n')); err != nil {
		log.Fatal(err)
	}
	if failed {
		os.Exit(1)
	}
	fmt.Printf("wrote %d image and %d video models × %d tiers to %s\n", len(cat.Models), len(videos), len(Tiers), *out)
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Index is what the website reads.
type Index struct {
	Tiers  []Tier       `json:"tiers"`
	Models []IndexModel `json:"models"`
	Videos []IndexVideo `json:"videos"`
}

// IndexModel is a model and its preset per tier id.
type IndexModel struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Arch    string                 `json:"arch"`
	Blurb   string                 `json:"blurb"`
	Presets map[string]IndexPreset `json:"presets"`
}

// IndexPreset summarises one generated manifest.
type IndexPreset struct {
	File     string      `json:"file"`
	Verdict  string      `json:"verdict"` // fits, swaps, partial, tight, no
	Summary  string      `json:"summary"`
	Download int64       `json:"download"`
	Size     string      `json:"size"`
	Files    []IndexFile `json:"files,omitempty"`
	Options  []string    `json:"options"`
	Notes    []fit.Note  `json:"notes"`
}

// IndexFile is one file a preset downloads.
type IndexFile struct {
	Role   string `json:"role"`
	Name   string `json:"name"`
	Quant  string `json:"quant"`
	Size   int64  `json:"size"`
	Source string `json:"source"`
}

type built struct {
	raw  []byte
	meta IndexPreset
}

// candidate is one combination of files and options for a tier.
type candidate struct {
	pick    map[string]File
	wtype   string // quantize an f16 checkpoint at load
	teOnCPU bool
	size    string
	report  fit.Report
	score   float64
}

// build picks the best combination that runs on the tier and writes the
// manifest.
func build(m Model, t Tier) (built, error) {
	tmpl, err := data.ReadFile("templates/" + m.ID + ".json")
	if err != nil {
		return built{}, err
	}
	hw := t.Info()
	sizes := []string{defaultSize(tmpl)}
	if sizes[0] != "1024x1024" && !strings.Contains(sizes[0], "match") {
		sizes = append(sizes, "1024x1024")
	}
	var best *candidate
	wtypes := []string{""}
	if _, ok := m.Components["model"]; ok {
		wtypes = append(wtypes, "q8_0")
	}
	for _, pick := range combos(m.Components) {
		for _, teCPU := range []bool{false, true} {
			if teCPU && (hw.Unified || !hasTE(m)) {
				continue
			}
			for _, wt := range wtypes {
				for si, size := range sizes {
					c := &candidate{pick: pick, wtype: wt, teOnCPU: teCPU, size: size}
					mf, err := assemble(m, t, tmpl, c)
					if err != nil {
						return built{}, err
					}
					w, h := wh(size)
					c.report = fit.Check(mf, "", hw, w, h)
					c.score = score(m, c, si)
					if best == nil || c.score > best.score {
						best = c
					}
				}
			}
		}
	}
	mf, err := assemble(m, t, tmpl, best)
	if err != nil {
		return built{}, err
	}
	mf.Description = describe(m, t, best)
	raw, err := manifest.Encode(mf)
	if err != nil {
		return built{}, err
	}
	doc := &manifest.Doc{Path: "/presets/" + m.ID + ".json", Raw: raw}
	doc.Manifest, doc.ParseErr = manifest.Parse(raw)
	if is := manifest.Validate(doc, false); is.HasErrors() {
		return built{}, fmt.Errorf("invalid manifest: %v", is)
	}
	return built{raw: raw, meta: meta(m, best, mf)}, nil
}

// score ranks a candidate: anything that runs beats anything that doesn't;
// then the diffusion model fitting in GPU memory, its quality, the text
// encoder staying on the GPU, its quality, and the native size.
func score(m Model, c *candidate, sizeIdx int) float64 {
	if c.report.Worst == fit.Error {
		// Nothing good runs here: the smallest download is the best bet.
		return -1e6 - float64(c.report.Weights)/(1<<30) - float64(sizeIdx)
	}
	s := 0.0
	partial := false
	for _, n := range c.report.Notes {
		switch {
		case strings.HasPrefix(n.Title, "The diffusion model"):
			// Streaming cost grows with what doesn't fit.
			partial = true
			s -= 300 + 30*float64(c.report.Diffusion-c.report.GPU)/(1<<30)
		case strings.HasPrefix(n.Title, "The text encoder"):
			s -= 40
		case n.Title == "Tight on system memory":
			s -= 60
		case n.Title == "Fits one model at a time":
			s -= 5
		}
	}
	if c.report.Worst == fit.Error {
		s -= 10000
	}
	s += 25 * float64(quality(m, "diffusion_model", c.pick)+quality(m, "model", c.pick))
	s += 8 * float64(quality(m, "llm", c.pick)+quality(m, "t5xxl", c.pick))
	if c.teOnCPU {
		// a CPU text encoder is fine for CLIP/T5, slow for big LLMs
		s -= 15 + float64(teSize(c.pick))/(1<<30)*4
	}
	if c.wtype != "" {
		s -= 30 // quantizing at load costs a little quality and load time
	}
	if sizeIdx > 0 {
		s -= 120
		if partial {
			s += 60
		}
	}
	return s
}

func quality(m Model, role string, pick map[string]File) int {
	for i, f := range m.Components[role] {
		if f.URL == pick[role].URL {
			return i
		}
	}
	return 0
}

func teSize(pick map[string]File) int64 {
	var n int64
	for _, r := range []string{"llm", "llm_vision", "t5xxl", "clip_l", "clip_g"} {
		n += pick[r].Size
	}
	return n
}

func hasTE(m Model) bool {
	for r := range m.Components {
		if r != "model" && r != "diffusion_model" && r != "vae" {
			return true
		}
	}
	return false
}

// combos enumerates one file per role.
func combos(c map[string][]File) []map[string]File {
	out := []map[string]File{{}}
	for role, files := range c {
		var next []map[string]File
		for _, p := range out {
			for _, f := range files {
				q := map[string]File{role: f}
				maps.Copy(q, p)
				next = append(next, q)
			}
		}
		out = next
	}
	return out
}

func dl(f File) *manifest.Download {
	return &manifest.Download{URL: f.URL, SHA256: f.SHA256, Size: f.Size}
}

// assemble fills the template with the candidate's files and options.
func assemble(m Model, t Tier, tmpl []byte, c *candidate) (*manifest.Manifest, error) {
	mf, err := manifest.Parse(tmpl)
	if err != nil {
		return nil, err
	}
	mf.SchemaRef = "https://raw.githubusercontent.com/xmhrnx/crucible/main/schema/manifest.schema.json"
	mf.SchemaVersion = manifest.SchemaVersion
	mf.ID = m.ID + "-" + t.ID
	mf.Name = m.Name + " · " + t.Label()
	mf.Backend = "sdcpp"
	comps := manifest.Components{}
	for _, role := range []string{"model", "diffusion_model", "vae", "clip_l", "clip_g", "t5xxl", "llm", "llm_vision"} {
		f, ok := c.pick[role]
		if !ok {
			continue
		}
		note := fmt.Sprintf("%s from %s", f.Quant, strings.TrimPrefix(f.Source, "https://huggingface.co/"))
		switch role {
		case "model":
			comps.Model = &manifest.Component{Download: dl(f), Notes: note}
		case "diffusion_model":
			comps.DiffusionModel = &manifest.Component{Download: dl(f), Notes: note}
		case "vae":
			comps.VAE = manifest.One(manifest.Component{Download: dl(f), Notes: note})
		default:
			comps.TextEncoders = append(comps.TextEncoders, manifest.TextEncoder{Role: role, Download: dl(f), Notes: note})
		}
	}
	mf.Components = comps
	if mf.EngineOptions == nil {
		mf.EngineOptions = new(engineOptions)
	}
	o := mf.EngineOptions
	o.KeepTextEncoderOnCPU = c.teOnCPU
	o.WeightType = c.wtype
	o.VAETiling = t.VRAM <= 12 && !t.Unified() && m.Arch != "minimax-h3-image"
	for i := range mf.Inputs {
		if mf.Inputs[i].Type == manifest.TypeSize && !strings.Contains(c.size, "match") {
			mf.Inputs[i].Default = c.size
		}
	}
	return mf, nil
}

func defaultSize(tmpl []byte) string {
	mf, err := manifest.Parse(tmpl)
	if err != nil {
		return "1024x1024"
	}
	for _, in := range mf.Inputs {
		if in.Type == manifest.TypeSize {
			if s, ok := in.Default.(string); ok && !strings.Contains(s, "match") {
				return s
			}
		}
	}
	return "1024x1024"
}

func wh(size string) (int, int) {
	var w, h int
	if _, err := fmt.Sscanf(size, "%dx%d", &w, &h); err != nil {
		return 1024, 1024
	}
	return w, h
}

// verdict names the fit for the website.
func verdict(r fit.Report) string {
	var b strings.Builder
	for _, n := range r.Notes {
		b.WriteString(n.Title + "|")
	}
	titles := b.String()
	switch {
	case r.Worst == fit.Error:
		return "no"
	case strings.Contains(titles, "The diffusion model"):
		return "partial"
	case strings.Contains(titles, "Tight on system memory") || strings.Contains(titles, "The text encoder"):
		return "tight"
	case strings.Contains(titles, "Fits one model at a time"):
		return "swaps"
	}
	return "fits"
}

var verdictText = map[string]string{
	"fits":    "Fits in GPU memory",
	"swaps":   "Fits one model at a time",
	"tight":   "Runs, with compromises",
	"partial": "Partly fits: slower steps",
	"no":      "Not recommended",
}

func describe(m Model, t Tier, c *candidate) string {
	parts := []string{"Tuned for " + t.Long()}
	for _, r := range []string{"diffusion_model", "model", "llm", "t5xxl"} {
		if f, ok := c.pick[r]; ok {
			label := map[string]string{"diffusion_model": "diffusion", "model": "checkpoint", "llm": "text encoder", "t5xxl": "T5"}[r]
			parts = append(parts, f.Quant+" "+label)
		}
	}
	if c.wtype != "" {
		parts = append(parts, "quantized to "+c.wtype+" at load")
	}
	if c.teOnCPU {
		parts = append(parts, "text encoder on the CPU")
	}
	parts = append(parts, strings.ToLower(verdictText[verdict(c.report)]))
	return strings.Join(parts, " · ")
}

func meta(m Model, c *candidate, mf *manifest.Manifest) IndexPreset {
	p := IndexPreset{Verdict: verdict(c.report), Size: c.size, Notes: c.report.Notes}
	p.Summary = verdictText[p.Verdict]
	for _, role := range []string{"model", "diffusion_model", "llm", "llm_vision", "t5xxl", "clip_l", "vae"} {
		f, ok := c.pick[role]
		if !ok {
			continue
		}
		p.Download += f.Size
		p.Files = append(p.Files, IndexFile{Role: role, Name: filepath.Base(f.URL), Quant: f.Quant, Size: f.Size, Source: f.Source})
	}
	o := mf.EngineOptions
	if o.FlashAttention {
		p.Options = append(p.Options, "flash attention")
	}
	if o.VAETiling {
		p.Options = append(p.Options, "VAE tiling")
	}
	if o.KeepTextEncoderOnCPU {
		p.Options = append(p.Options, "text encoder on CPU")
	}
	if o.WeightType != "" {
		p.Options = append(p.Options, o.WeightType+" at load")
	}
	return p
}
