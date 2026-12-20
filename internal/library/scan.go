package library

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"crucible/internal/manifest"
)

// Guess is a model file and the role a folder scan thinks it has.
type Guess struct {
	Path string
	Role string // "", "model", "diffusion_model", "vae", "clip_l", …, "preview_decoder", "lora"
	Size int64
	Why  string
}

var modelExts = map[string]bool{".gguf": true, ".safetensors": true, ".ckpt": true, ".sft": true}

// ScanFolder guesses the role of every model file in dir from its name
// and, for diffusion models, its header.
func ScanFolder(dir string) ([]Guess, error) {
	var out []Guess
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !modelExts[strings.ToLower(filepath.Ext(p))] {
			return err
		}
		info, _ := d.Info()
		g := Guess{Path: p}
		if info != nil {
			g.Size = info.Size()
		}
		g.Role, g.Why = guessRole(p, g.Size)
		out = append(out, g)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out, err
}

func guessRole(path string, size int64) (string, string) {
	n := strings.ToLower(filepath.Base(path))
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(n, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("qwen3vl", "qwen3-vl", "qwen3_vl"):
		return "llm", "Qwen3-VL text encoder"
	case has("minimax_h3_audio_vae"):
		return "audio_vae", "MiniMax H3 audio VAE"
	case has("minimax_h3_fl2va", "minimax_h3_ref2va"):
		return "diffusion_model", "MiniMax H3 video weights"
	case has("clipproj", "text_connector"):
		return "embeddings_connectors", "Text projection"
	case has("minimax_h3_image", "minimax-h3-image") && !has("vae"):
		return "diffusion_model", "MiniMax H3 Image weights"
	case has("mmproj"):
		return "llm_vision", "name contains mmproj"
	case has("taesd", "taef1", "tae_", "taesdxl"):
		return "preview_decoder", "tiny autoencoder name"
	case has("lora", "lightning", "lcm-"):
		return "lora", "name contains lora"
	case has("vae", "ae.safetensors") || n == "ae.sft":
		return "vae", "name contains vae"
	case has("clip_l", "clip-l"):
		return "clip_l", "name contains clip_l"
	case has("clip_g", "clip-g"):
		return "clip_g", "name contains clip_g"
	case has("clip_vision", "clip-vision"):
		return "clip_vision", "CLIP vision encoder"
	case has("t5xxl", "t5-xxl", "umt5", "byt5", "by-t5"):
		return "t5xxl", "name contains t5"
	case has("qwen3-4b", "qwen3_4b", "qwen_3_4b"):
		return "llm", "Qwen3 4B text encoder"
	case has("qwen2.5-vl", "qwen2_5_vl", "qwen2.5vl", "qwen_2.5_vl"):
		return "llm", "Qwen2.5-VL text encoder"
	case has("z_image", "z-image", "chroma-unlocked", "hunyuanvideo1.5", "wan2.1_t2v", "wan2.2_ti2v"):
		return "diffusion_model", "diffusion model name"
	}
	if info, err := manifest.ReadHeader(path); err == nil {
		for _, t := range info.Tensors {
			switch {
			case strings.Contains(t, "cond_stage_model") || strings.Contains(t, "conditioner.embedders"):
				return "model", "checkpoint with text encoders inside"
			case strings.Contains(t, "double_blocks") || strings.Contains(t, "transformer_blocks") || strings.Contains(t, "joint_blocks"):
				return "diffusion_model", "diffusion transformer tensors"
			}
		}
	}
	if size > 2<<30 {
		return "diffusion_model", "largest file"
	}
	return "", ""
}
