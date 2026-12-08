package run

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// stageToolbar sits above the stage: what's shown, the compare mode and
// actions on the shown output.
type stageToolbar struct {
	s       *store.Store
	compare *giode.SegmentedElement
	useIn   *components.IconAction
	params  *components.IconAction
	reveal  *components.IconAction
	copy    *components.IconAction

	entry jobs.HistoryEntry
}

func newStageToolbar(s *store.Store) *stageToolbar {
	t := &stageToolbar{s: s}
	t.compare = giode.Input.Segmented("Slider", "Side by side", "Result").
		Icons(theme.Icon("compare", 13, ""), theme.Icon("columns", 13, ""), theme.Icon("images", 13, "")).
		OnChange(func(i int) { s.Compare = store.CompareMode(i) })
	t.compare.Styles(giode.Styles{Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
	t.useIn = components.NewIconAction("rotate", "Use as input (chain another edit)", func() { useAsInput(s, t.entry.Path) })
	t.params = components.NewIconAction("sliders", "Send parameters to the form", func() { s.Error(s.RestoreFromPNG(t.entry.Path)) })
	t.reveal = components.NewIconAction("external", store.RevealLabel(), func() { s.Error(store.Reveal(t.entry.Path)) })
	t.copy = components.NewIconAction("hash", "Copy seed", func() {
		s.App.SetClipboard(strconv.FormatInt(t.entry.Record.Seed, 10))
		s.Toast(giode.ToastSuccess, "Seed copied")
	})
	return t
}

// useAsInput puts an output into the active form's image input.
func useAsInput(s *store.Store, path string) {
	f := s.ActiveForm()
	if f == nil {
		return
	}
	in, ok := f.ImageInput()
	if !ok {
		s.Toast(giode.ToastInfo, "This model takes no input image")
		return
	}
	iv := f.Images()
	iv.Paths, iv.Folder = []string{path}, ""
	if iv.Mode == "" || iv.Mode == "batch" {
		iv.Mode = "single"
	}
	f.Values[in.ID] = iv
	f.Rev++
	s.Viewing = ""
	s.Toast(giode.ToastSuccess, "Output set as the input image")
}

// View lays out the toolbar for the shown output (entry.Path "" when the
// stage shows something else) and whether compare applies.
func (t *stageToolbar) View(title, meta string, entry jobs.HistoryEntry, canCompare bool) giode.Element {
	t.entry = entry
	if int(t.s.Compare) != t.compare.Selected() {
		t.compare.SetSelected(int(t.s.Compare))
	}
	kids := []giode.Element{
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: 2},
			giode.Text(title, giode.Styles{FontSize: theme.SizeBase, FontWeight: giode.FontWeightSemiBold, Color: theme.Text, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}),
			giode.Text(meta, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis})),
	}
	if canCompare {
		kids = append(kids, t.compare)
	}
	if entry.Path != "" {
		kids = append(kids, t.copy.View(false), t.params.View(false), t.useIn.View(false), t.reveal.View(false))
	}
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, MinHeight: 36}, kids...)
}

// outputMeta describes an output: seed, size, steps, time.
func outputMeta(e jobs.HistoryEntry) string {
	p := e.Record.Params
	return fmt.Sprintf("seed %d · %d×%d · %d steps · %s · %.1fs · %s", e.Record.Seed, p.Width, p.Height, p.SampleSteps, p.SampleMethod,
		float64(e.Record.DurationMs)/1000, filepath.Base(e.Path))
}
