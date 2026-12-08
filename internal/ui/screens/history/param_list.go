package history

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
)

// paramList shows the parameters an output was made with.
func paramList(rec jobs.Record) giode.Element {
	p := rec.Params
	rows := []giode.Element{
		components.KVRow("Model", rec.ManifestName+" ("+rec.ManifestID+")"),
		components.KVRow("Prompt", or(p.Prompt, "—")),
	}
	if p.NegativePrompt != "" {
		rows = append(rows, components.KVRow("Negative", p.NegativePrompt))
	}
	rows = append(rows,
		components.KVRow("Seed", strconv.FormatInt(rec.Seed, 10)),
		components.KVRow("Size", fmt.Sprintf("%d × %d", p.Width, p.Height)),
		components.KVRow("Sampler", fmt.Sprintf("%s · %d steps", p.SampleMethod, p.SampleSteps)),
		components.KVRow("Guidance", fmt.Sprintf("cfg %.2g · guidance %.2g", p.CFGScale, p.Guidance)),
	)
	if len(p.RefImages) > 0 || p.InitImage != "" {
		var names []string
		for _, r := range append(p.RefImages, p.InitImage) {
			if r != "" {
				names = append(names, filepath.Base(r))
			}
		}
		rows = append(rows, components.KVRow("Inputs", strings.Join(names, ", ")))
	}
	for _, l := range p.LoRAs {
		rows = append(rows, components.KVRow("LoRA", fmt.Sprintf("%s @ %.2f", filepath.Base(l.Path), l.Strength)))
	}
	rows = append(rows,
		components.KVRow("Backend", rec.Backend+" "+rec.SDCppCommit),
		components.KVRow("Time", fmt.Sprintf("%.1fs · %s", float64(rec.DurationMs)/1000, rec.Created.Format("2006-01-02 15:04:05"))),
		components.KVRow("App", rec.AppVersion),
	)
	return giode.Stack(giode.Styles{Width: -1, Gap: 8}, rows...)
}

func or(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
