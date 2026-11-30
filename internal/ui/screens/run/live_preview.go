package run

import (
	"fmt"
	"github.com/xmhrnx/giode/styles/properties"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// livePreview shows the latent preview while a job samples, or the input
// image dimmed, with a big step counter.
func livePreview(s *store.Store, j *jobs.Job) giode.Element {
	img := s.Images.Thumb(j.Preview, store.DisplaySide)
	if img == nil && len(j.InputImages) > 0 {
		img = s.Images.Thumb(j.InputImages[0], 512)
	}
	label := "Preparing"
	switch j.Phase {
	case engine.PhaseLoad:
		label = "Loading model"
	case engine.PhaseEncode:
		label = "Encoding"
	case engine.PhaseSample:
		label = fmt.Sprintf("Step %d / %d", j.Step, j.Total)
	case engine.PhaseDecode:
		label = "Decoding"
	}
	badge := giode.Row(giode.Styles{Position: giode.PositionAbsolute, Top: 14, Left: 14, Gap: 8, Align: giode.AlignCenter,
		Padding: giode.SymmetricInset(12, 6), BorderRadius: 99, Background: "#000000b0"},
		giode.Spinner(giode.Styles{Width: 12, Height: 12, Color: "#ffffff"}),
		giode.Text(label, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightSemiBold, Color: "#ffffff"}))
	opacity := properties.Opacity(1)
	if j.Preview == "" {
		opacity = 0.35
	}
	return giode.Box(giode.Styles{Width: -1, Height: -1},
		giode.Box(giode.Styles{Width: -1, Height: -1, Opacity: opacity}, components.ImageFrame(img, img == nil)),
		badge)
}
