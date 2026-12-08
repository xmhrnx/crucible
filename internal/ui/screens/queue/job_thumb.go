package queue

import (
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// jobThumb shows a job's best picture: its output, its live preview or
// its input; an icon when it has none.
func jobThumb(s *store.Store, j *jobs.Job, size int) giode.Element {
	path := j.Preview
	if len(j.Outputs) > 0 {
		path = j.Outputs[0].Path
	} else if path == "" && len(j.InputImages) > 0 {
		path = j.InputImages[0]
	}
	var body giode.Element
	if path == "" {
		body = giode.Box(giode.Styles{Width: -1, Height: -1, Align: giode.AlignCenter, Justify: giode.JustifyCenter},
			theme.Icon("flame", size/3, theme.Subtle))
	} else {
		img := s.Images.Thumb(path, 256)
		body = components.ImageFrame(img, img == nil)
	}
	return giode.Box(giode.Styles{Width: properties.Width(size), Height: properties.Height(size), BorderRadius: theme.RadiusMD,
		Overflow: giode.OverflowHidden, Background: theme.Sunken, BorderColor: theme.Border, BorderWidth: 1}, body)
}
