// Package theme holds the app's colors, type scale, shared styles, fonts
// and icons.
package theme

import "github.com/xmhrnx/giode/v2"

// Apply installs the light and dark palettes and switches to mode. The
// look is molten metal: ember orange and gold on warm graphite, warm paper
// in light mode, with cool steel as the contrast color.
func Apply(mode string) {
	dark := giode.DefaultDarkPalette
	dark.Primary = "#ff7a2f"
	dark.Secondary = "#7cc4d6"
	dark.Background = "#0f0d0c"
	dark.Surface = "#171413"
	dark.Text = "#f1ebe5"
	dark.Border = "#2c2622"
	dark.OnPrimary = "#1c0d04"
	dark.Muted = "#a69c93"
	dark.Accent = "#ffc04a"
	dark.Success = "#7bd48f"
	dark.Warning = "#f4b740"
	dark.Danger = "#f2685a"
	dark.Info = "#7cc4d6"
	dark.Custom = map[string]giode.Color{
		"sidebar":     "#121010",
		"raised":      "#1f1a17",
		"sunken":      "#0b0a09",
		"hover":       "#26201c",
		"selected":    "#2f1f14",
		"subtle":      "#6f665f",
		"stage":       "#080706",
		"checker":     "#151211",
		"primarySoft": "#35200f",
		"dangerSoft":  "#3a1c19",
		"warningSoft": "#382b13",
		"successSoft": "#18301f",
		"infoSoft":    "#16292e",
		"archFlux":    "#7cc4d6",
		"archQwen":    "#f28fb0",
		"archSDXL":    "#b9a2f5",
		"archSD3":     "#ffb066",
		"archSD1":     "#8fd6a0",
		"archMiniMax": "#ff8f6b",
		"ember":       "#d9441c",
		"glow":        "#fff0c4",
	}
	light := giode.DefaultLightPalette
	light.Primary = "#d9530f"
	light.Secondary = "#2c7a8c"
	light.Background = "#f6f1ea"
	light.Surface = "#fffcf8"
	light.Text = "#1e1813"
	light.Border = "#e3d8cb"
	light.OnPrimary = "#ffffff"
	light.Muted = "#6e6157"
	light.Accent = "#c58400"
	light.Success = "#2f8a4b"
	light.Warning = "#b57400"
	light.Danger = "#c7362a"
	light.Info = "#2c7a8c"
	light.Custom = map[string]giode.Color{
		"sidebar":     "#efe7dc",
		"raised":      "#fffcf8",
		"sunken":      "#f0e9df",
		"hover":       "#e9dfd2",
		"selected":    "#fbe2cc",
		"subtle":      "#9c8f83",
		"stage":       "#e8e0d5",
		"checker":     "#e1d8cc",
		"primarySoft": "#fde6d3",
		"dangerSoft":  "#fbe4e1",
		"warningSoft": "#fbefd6",
		"successSoft": "#dff1e4",
		"infoSoft":    "#dcedf1",
		"archFlux":    "#1f6f80",
		"archQwen":    "#b0336a",
		"archSDXL":    "#6a46c9",
		"archSD3":     "#b8560a",
		"archSD1":     "#2f7a45",
		"archMiniMax": "#c2410c",
		"ember":       "#b8360f",
		"glow":        "#fff6dc",
	}
	giode.SetPalette(giode.ModeDark, dark)
	giode.SetPalette(giode.ModeLight, light)
	SetMode(mode)
}

// SetMode switches between "dark" and "light".
func SetMode(mode string) {
	if mode == "light" {
		giode.SetMode(giode.ModeLight)
		return
	}
	giode.SetMode(giode.ModeDark)
}
