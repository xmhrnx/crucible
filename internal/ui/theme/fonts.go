package theme

import (
	_ "embed"

	"github.com/xmhrnx/giode/v2"
)

var (
	//go:embed fonts/Inter-Regular.ttf
	interRegular []byte
	//go:embed fonts/Inter-Medium.ttf
	interMedium []byte
	//go:embed fonts/Inter-SemiBold.ttf
	interSemiBold []byte
	//go:embed fonts/Inter-Bold.ttf
	interBold []byte
	//go:embed fonts/JetBrainsMono-Regular.ttf
	monoRegular []byte
	//go:embed fonts/JetBrainsMono-Medium.ttf
	monoMedium []byte
)

// Font families.
const (
	FontUI   = "Inter"
	FontMono = "JetBrains Mono"
)

// RegisterFonts registers Inter for the UI and JetBrains Mono for code,
// with the Go fonts as a fallback for other scripts.
func RegisterFonts() error {
	giode.UseGofont()
	return giode.RegisterFont(
		giode.FontFile{Family: FontUI, Data: interRegular},
		giode.FontFile{Family: FontUI, Weight: giode.FontWeightMedium, Data: interMedium},
		giode.FontFile{Family: FontUI, Weight: giode.FontWeightSemiBold, Data: interSemiBold},
		giode.FontFile{Family: FontUI, Weight: giode.FontWeightBold, Data: interBold},
		giode.FontFile{Family: FontMono, Data: monoRegular},
		giode.FontFile{Family: FontMono, Weight: giode.FontWeightMedium, Data: monoMedium},
	)
}
