package shell

import (
	"fmt"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// ImportReport shows, once, what an imported ComfyUI workflow couldn't
// carry over.
type ImportReport struct {
	s      *store.Store
	open   bool
	shown  *store.ImportReport
	dialog *giode.DialogElement
	ok     *giode.ButtonElement
}

// reportLines is how many notes the dialog lists before summing up.
const reportLines = 12

// NewImportReport builds the dialog.
func NewImportReport(s *store.Store) *ImportReport {
	r := &ImportReport{s: s}
	r.ok = components.NewButton(components.ButtonPrimary, "OK", "", r.close)
	r.dialog = giode.Dialog(&r.open, r.content, giode.Styles{Background: theme.Surface, BorderRadius: theme.RadiusXL,
		BorderColor: theme.Border, BorderWidth: 1, Width: 560})
	return r
}

func (r *ImportReport) close() {
	r.open = false
	r.s.ImportReport = nil
}

// View lays the dialog out (it takes no space); it opens when the store
// has a new report.
func (r *ImportReport) View() giode.Element {
	if rep := r.s.ImportReport; rep != nil && rep != r.shown {
		r.shown, r.open = rep, true
	}
	if !r.open && r.s.ImportReport != nil {
		r.s.ImportReport = nil
	}
	return r.dialog
}

func (r *ImportReport) content() giode.Element {
	rep := r.shown
	if rep == nil {
		return components.Hidden()
	}
	return giode.Stack(giode.Styles{Gap: theme.Gap4, Width: -1},
		giode.Text("Imported "+rep.Name, giode.Styles{FontSize: theme.SizeLG, FontWeight: giode.FontWeightSemiBold, Color: theme.Text}),
		giode.Text("The manifest is open in the editor. Check these before running it:", giode.Styles{FontSize: theme.SizeBase, Color: theme.Muted}),
		r.list(),
		giode.Row(giode.Styles{Gap: theme.Gap2, Justify: giode.JustifyEnd, Width: -1}, r.ok),
	)
}

func (r *ImportReport) list() giode.Element {
	rep := r.shown
	var lines []string
	if len(rep.Missing) > 0 {
		lines = append(lines, "Not found in the models folder (set the paths in the editor): "+strings.Join(rep.Missing, ", "))
	}
	lines = append(lines, rep.Notes...)
	if len(lines) > reportLines {
		more := len(lines) - reportLines + 1
		lines = append(lines[:reportLines-1], fmt.Sprintf("…and %d more (the CLI's import-comfy lists them all)", more))
	}
	rows := make([]giode.Element, len(lines))
	for i, l := range lines {
		rows[i] = giode.Text("•  "+l, giode.Styles{FontSize: theme.SizeSM, Color: theme.Text, Width: -1})
	}
	return giode.Stack(giode.Styles{Gap: theme.Gap2, Width: -1}, rows...)
}
