package theme

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"
)

// Card is a raised panel with a hairline border.
func Card() giode.Styles {
	return giode.Styles{
		FlexDirection: giode.FlexDirectionColumn,
		Background:    Surface,
		BorderColor:   Border,
		BorderWidth:   1,
		BorderRadius:  RadiusLG,
		Padding:       giode.UniformInset(Gap4),
		Gap:           Gap3,
	}
}

// Label is the small caps label above form fields.
func Label() giode.Styles {
	return giode.Styles{FontSize: SizeSM, FontWeight: giode.FontWeightMedium, Color: Muted}
}

// Overline is the tiny uppercase section label.
func Overline() giode.Styles {
	return giode.Styles{FontSize: SizeXS, FontWeight: giode.FontWeightSemiBold, Color: Subtle,
		TextTransform: giode.TextTransformUppercase, LetterSpacing: 0.6}
}

// Body is default text.
func Body() giode.Styles { return giode.Styles{FontSize: SizeBase, Color: Text} }

// Caption is secondary text.
func Caption() giode.Styles { return giode.Styles{FontSize: SizeSM, Color: Muted} }

// Mono is monospaced text for paths, JSON and logs.
func Mono(size float32) giode.Styles {
	return giode.Styles{FontFamily: FontMono, FontSize: properties.FontSize(size), Color: Text}
}

// Title is a screen title.
func Title() giode.Styles {
	return giode.Styles{FontSize: SizeXL, FontWeight: giode.FontWeightSemiBold, Color: Text, LetterSpacing: -0.2}
}

// Field is the style of text inputs.
func Field() giode.Styles {
	return giode.Styles{Background: Sunken, BorderColor: Border, BorderRadius: RadiusMD, Color: Text, FontSize: SizeBase}
}

// PrimaryButton is the filled accent button.
func PrimaryButton() giode.Styles {
	return giode.Styles{Background: Primary, Color: OnPrimary, BorderRadius: RadiusMD, FontSize: SizeBase,
		FontWeight: giode.FontWeightSemiBold, Padding: giode.SymmetricInset(14, 8)}
}

// GhostButton is a quiet text button.
func GhostButton() giode.Styles {
	return giode.Styles{Background: Hover, Color: Text, BorderRadius: RadiusMD, FontSize: SizeBase,
		FontWeight: giode.FontWeightMedium, Padding: giode.SymmetricInset(12, 7)}
}

// OutlineButton is a bordered button.
func OutlineButton() giode.Styles {
	return giode.Styles{BorderColor: Border, Color: Text, BorderRadius: RadiusMD, FontSize: SizeBase,
		FontWeight: giode.FontWeightMedium, Padding: giode.SymmetricInset(12, 7)}
}

// DangerButton is a destructive button.
func DangerButton() giode.Styles {
	return giode.Styles{Background: Danger, Color: "#ffffff", BorderRadius: RadiusMD, FontSize: SizeBase,
		FontWeight: giode.FontWeightSemiBold, Padding: giode.SymmetricInset(14, 8)}
}

// ScrollBar is the quiet scrollbar used everywhere.
func ScrollBar() giode.ScrollBar {
	return giode.ScrollBar{Width: 6, ThumbColor: "theme.subtle/0.5", TrackColor: "transparent", Inset: 3, AutoHide: true}
}
