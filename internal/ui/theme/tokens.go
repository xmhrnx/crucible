package theme

import "github.com/xmhrnx/giode/v2"

// Colors, as theme tokens so they follow light and dark mode.
const (
	Bg          giode.Color = "theme.background"
	Surface     giode.Color = "theme.surface"
	Raised      giode.Color = "theme.raised"
	Sunken      giode.Color = "theme.sunken"
	Sidebar     giode.Color = "theme.sidebar"
	Hover       giode.Color = "theme.hover"
	Selected    giode.Color = "theme.selected"
	Stage       giode.Color = "theme.stage"
	Checker     giode.Color = "theme.checker"
	Border      giode.Color = "theme.border"
	Text        giode.Color = "theme.text"
	Muted       giode.Color = "theme.muted"
	Subtle      giode.Color = "theme.subtle"
	Primary     giode.Color = "theme.primary"
	PrimarySoft giode.Color = "theme.primarySoft"
	OnPrimary   giode.Color = "theme.onprimary"
	Accent      giode.Color = "theme.accent"
	Secondary   giode.Color = "theme.secondary"
	Success     giode.Color = "theme.success"
	SuccessSoft giode.Color = "theme.successSoft"
	Warning     giode.Color = "theme.warning"
	WarningSoft giode.Color = "theme.warningSoft"
	Danger      giode.Color = "theme.danger"
	DangerSoft  giode.Color = "theme.dangerSoft"
	Info        giode.Color = "theme.info"
	InfoSoft    giode.Color = "theme.infoSoft"
	Ember       giode.Color = "theme.ember"
	Glow        giode.Color = "theme.glow"
)

// Molten is the brand gradient: ember orange into gold.
func Molten(angle float32) *giode.LinearGradient {
	return giode.Linear(angle, Primary, Accent)
}

// Type scale (sp).
const (
	SizeXS    = 11
	SizeSM    = 12
	SizeBase  = 13
	SizeMD    = 14
	SizeLG    = 16
	SizeXL    = 20
	SizeTitle = 24
)

// Spacing and radii (dp).
const (
	Gap1     = 4
	Gap2     = 8
	Gap3     = 12
	Gap4     = 16
	Gap5     = 20
	Gap6     = 24
	RadiusSM = 6
	RadiusMD = 8
	RadiusLG = 12
	RadiusXL = 16

	SidebarWidth   = 256
	FormPanelWidth = 380
	StatusBarH     = 30
)

// ArchColor is a stable accent per architecture family for badges.
func ArchColor(arch string) giode.Color {
	switch {
	case len(arch) >= 4 && arch[:4] == "flux":
		return "theme.archFlux"
	case len(arch) >= 4 && arch[:4] == "qwen":
		return "theme.archQwen"
	case arch == "sdxl":
		return "theme.archSDXL"
	case arch == "sd3":
		return "theme.archSD3"
	case len(arch) >= 7 && arch[:7] == "minimax":
		return "theme.archMiniMax"
	}
	return "theme.archSD1"
}
