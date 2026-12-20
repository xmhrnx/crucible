package manifest

import (
	"path/filepath"
	"strings"
)

// llmEncoders names the language model each architecture encodes prompts
// with, for the message when the llm slot holds a different one.
var llmEncoders = map[string]string{
	"z-image":           "Qwen3 4B",
	"z-image-turbo":     "Qwen3 4B",
	"hunyuan-video-1.5": "Qwen2.5-VL 7B",
	"qwen-image":        "Qwen2.5-VL 7B (Qwen-Image) or Qwen3-VL 8B (Qwen-Image 2.1)",
	"qwen-image-edit":   "Qwen2.5-VL 7B",
	"minimax-h3":        "Qwen3-VL 32B (MiniMax H3)",
	"minimax-h3-ref2va": "Qwen3-VL 32B (MiniMax H3)",
	"minimax-h3-image":  "qwen3vl_32b_minimax_h3 (or Qwen3-VL 4B/8B with a text connector)",
}

// isQwen35 reports whether a header is a Qwen 3.5 language model: its
// layers mix in gated linear attention, which no Crucible architecture
// encodes prompts with. ComfyUI's model repos ship these next to the text
// encoders as prompt rewriters (qwen3.5_9b…, …_pe_…).
func isQwen35(info FileInfo) bool {
	if info.Format == "gguf" {
		return strings.HasPrefix(info.Architecture, "qwen35") || strings.HasPrefix(info.Architecture, "qwen3next")
	}
	for _, t := range info.Tensors {
		if strings.Contains(t, ".linear_attn.") {
			return true
		}
	}
	return false
}

// checkLLMFamily flags a prompt-rewriting Qwen 3.5 model in the llm slot.
// stable-diffusion.cpp builds the slot as the architecture's own encoder
// and aborts on the first layer whose shape differs, taking the worker
// down instead of reporting an error.
func checkLLMFamily(is *Issues, m *Manifest, slot Slot, file string) {
	if slot.Role != "llm" {
		return
	}
	info, err := ReadHeader(file)
	if err != nil || !isQwen35(info) {
		return
	}
	use := ""
	if e := llmEncoders[m.Architecture]; e != "" {
		use = "; use " + e
	}
	sev := Error
	crash := ", and stable-diffusion.cpp crashes loading it"
	if m.Backend == "torch" {
		sev, crash = Warning, ""
	}
	is.add(sev, slot.Pointer+"/path",
		"%s is a Qwen 3.5 language model, which ComfyUI uses to rewrite prompts, not the text encoder this model was trained with%s%s",
		filepath.Base(file), crash, use)
}
