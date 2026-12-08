package run

import (
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/theme"
)

var phaseShort = map[string]string{"load": "load", "encode": "encode", "sample": "sample", "decode": "decode"}

// phaseSummary lists the finished phases with their times.
func phaseSummary(j *jobs.Job) giode.Element {
	var parts []string
	for _, p := range j.Phases {
		parts = append(parts, phaseShort[p.Phase]+" "+dur(p.Took))
	}
	text := "No phase finished yet"
	if len(parts) > 0 {
		text = strings.Join(parts, "  ·  ")
	}
	return giode.Text(text, giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})
}
