package run

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// failureNote shows why the last run of a manifest failed, until it runs
// again.
func failureNote(r *jobs.Runner, path string) giode.Element {
	for _, j := range r.Recent {
		if j.ManifestPath != path {
			continue
		}
		if j.Status != jobs.Failed {
			break
		}
		return giode.Box(giode.Styles{Width: -1, Padding: giode.UniformInset(10), Background: theme.DangerSoft, BorderRadius: theme.RadiusMD},
			giode.Text("Last run failed: "+j.Err, giode.Styles{FontSize: theme.SizeXS, Color: theme.Danger, MaxLines: 4, TextOverflow: giode.TextOverflowEllipsis}))
	}
	return components.Hidden()
}
