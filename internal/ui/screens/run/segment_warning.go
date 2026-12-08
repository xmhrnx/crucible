package run

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
)

// segmentWarning explains a slow run when the engine streams the model
// through the GPU in pieces.
func segmentWarning(j *jobs.Job) giode.Element {
	if j.Segments < 2 {
		return components.Hidden()
	}
	return components.Banner(components.BannerWarning,
		fmt.Sprintf("Running in %d segments", j.Segments),
		"The model plus its working memory is bigger than the GPU memory budget, so weights are moved in and out every step. "+
			"In the manifest's engine options, raise the GPU memory budget (max_vram) or turn on “Never split the model into segments”.")
}
