package main

import (
	"fmt"

	"crucible/internal/engine"
	"crucible/internal/hwinfo"
)

type engineOptions = engine.Options

// Tier is a class of machine: a GPU vendor and its memory, with the system
// RAM such a machine usually has.
type Tier struct {
	ID     string `json:"id"`
	Vendor string `json:"vendor"` // nvidia, amd, intel, apple
	VRAM   int    `json:"vram"`   // GB; unified memory for Apple
	RAM    int    `json:"ram"`    // GB assumed
	Hint   string `json:"hint"`   // example GPUs
}

// Unified reports Apple silicon.
func (t Tier) Unified() bool { return t.Vendor == "apple" }

// Label is the short name: "NVIDIA 12 GB".
func (t Tier) Label() string {
	return map[string]string{"nvidia": "NVIDIA", "amd": "AMD", "intel": "Intel Arc", "apple": "Apple M-series"}[t.Vendor] +
		fmt.Sprintf(" %d GB", t.VRAM)
}

// Long is the label with the assumed RAM.
func (t Tier) Long() string {
	if t.Unified() {
		return fmt.Sprintf("Apple M-series with %d GB unified memory", t.VRAM)
	}
	return fmt.Sprintf("%s (%s) with %d GB system RAM", t.Label(), t.Hint, t.RAM)
}

// Info is the machine the fit estimate assumes.
func (t Tier) Info() hwinfo.Info {
	gb := int64(hwinfo.GB)
	switch t.Vendor {
	case "apple":
		ram := int64(t.VRAM) * gb
		return hwinfo.Info{Accelerator: "metal", Unified: true, RAM: ram, VRAM: hwinfo.MetalBudget(ram)}
	case "nvidia":
		return hwinfo.Info{Accelerator: "cuda", VRAM: int64(t.VRAM) * gb, RAM: int64(t.RAM) * gb}
	}
	return hwinfo.Info{Accelerator: "vulkan", VRAM: int64(t.VRAM) * gb, RAM: int64(t.RAM) * gb}
}

// Tiers are the machines the website has presets for.
var Tiers = []Tier{
	{"nvidia-8gb", "nvidia", 8, 16, "RTX 4060, 3070, 5060"},
	{"nvidia-12gb", "nvidia", 12, 32, "RTX 3060, 4070, 5070"},
	{"nvidia-16gb", "nvidia", 16, 32, "RTX 4060 Ti 16 GB, 4080, 5070 Ti, 5080"},
	{"nvidia-24gb", "nvidia", 24, 64, "RTX 3090, 4090"},
	{"nvidia-32gb", "nvidia", 32, 64, "RTX 5090"},
	{"nvidia-48gb", "nvidia", 48, 128, "RTX 6000 Ada, A6000"},
	{"nvidia-96gb", "nvidia", 96, 192, "RTX PRO 6000 Blackwell"},
	{"amd-8gb", "amd", 8, 16, "RX 7600, 6600 XT"},
	{"amd-12gb", "amd", 12, 32, "RX 7700 XT, 6700 XT"},
	{"amd-16gb", "amd", 16, 32, "RX 9070 XT, 7800 XT, 6800"},
	{"amd-20gb", "amd", 20, 32, "RX 7900 XT"},
	{"amd-24gb", "amd", 24, 64, "RX 7900 XTX"},
	{"amd-32gb", "amd", 32, 64, "Radeon AI PRO R9700, PRO W7800"},
	{"amd-48gb", "amd", 48, 128, "Radeon PRO W7900"},
	{"intel-8gb", "intel", 8, 16, "Arc A750, A580"},
	{"intel-12gb", "intel", 12, 32, "Arc B580"},
	{"intel-16gb", "intel", 16, 32, "Arc A770 16 GB, Pro B50"},
	{"intel-24gb", "intel", 24, 64, "Arc Pro B60"},
	{"intel-32gb", "intel", 32, 64, "Arc Pro B60 / B70 class"},
	{"apple-16gb", "apple", 16, 16, "M1–M5 base"},
	{"apple-24gb", "apple", 24, 24, "M2–M5"},
	{"apple-32gb", "apple", 32, 32, "M-series Pro/Max"},
	{"apple-36gb", "apple", 36, 36, "M3 Max, M4 Pro"},
	{"apple-48gb", "apple", 48, 48, "M4 Pro, M5 Pro"},
	{"apple-64gb", "apple", 64, 64, "M-series Max"},
	{"apple-96gb", "apple", 96, 96, "M2/M3 Max, Ultra"},
	{"apple-128gb", "apple", 128, 128, "M-series Max"},
	{"apple-192gb", "apple", 192, 192, "M2 Ultra"},
	{"apple-256gb", "apple", 256, 256, "M3 Ultra"},
	{"apple-512gb", "apple", 512, 512, "M3 Ultra"},
}
