package run

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// stage is the right side of the Create screen: input, live preview,
// result with before/after, or the mask painter.
type stage struct {
	s       *store.Store
	toolbar *stageToolbar
	compare *compareView
	painter *maskPainter
	strip   *outputStrip
}

func newStage(s *store.Store) *stage {
	return &stage{s: s, toolbar: newStageToolbar(s), compare: newCompareView(), painter: newMaskPainter(), strip: newOutputStrip(s)}
}

func (st *stage) View() giode.Element {
	s := st.s
	f := s.ActiveForm()
	if f == nil {
		return st.frame(components.EmptyState("flame", "Your images appear here", "Pick a model in the sidebar to begin.", nil), nil)
	}
	inputs, _ := jobs.ExpandImages(jobs.ImageValue{Paths: f.Images().Paths})
	header, body := st.content(f, inputs)
	return st.frame(body, header, st.strip.View(f.Path, st.shown(f)))
}

// shown is the output path on stage, or "".
func (st *stage) shown(f *store.Form) string {
	if st.s.Viewing != "" {
		return st.s.Viewing
	}
	if j := st.s.Runner.Current; j != nil && j.ManifestPath == f.Path {
		return ""
	}
	if out := outputsFor(st.s, f.Path, 1); len(out) > 0 {
		if len(f.Images().Paths) == 0 || beforeOf(out[0]) == f.Images().Paths[0] {
			return out[0].Path
		}
	}
	return ""
}

func (st *stage) content(f *store.Form, inputs []string) (header, body giode.Element) {
	s := st.s
	none := jobs.HistoryEntry{}
	if s.Painting {
		in, _ := f.ImageInput()
		var img = s.Images.Thumb(first(inputs), store.DisplaySide)
		return st.toolbar.View("Paint mask", "White areas are regenerated · drag to paint", none, false),
			st.painter.View(f.Mask(in.ID), img)
	}
	if j := s.Runner.Current; j != nil && j.ManifestPath == f.Path && s.Viewing == "" {
		return st.toolbar.View("Generating…", j.InputName, none, false), livePreview(s, j)
	}
	if out := st.shown(f); out != "" {
		e, _ := entryFor(s, out)
		after := s.Images.Thumb(out, store.DisplaySide)
		before := s.Images.Thumb(beforeOf(e), store.DisplaySide)
		canCompare := beforeOf(e) != "" && hasTask(f.Manifest, "edit")
		header = st.toolbar.View(e.Record.ManifestName, outputMeta(e), e, canCompare)
		switch {
		case !canCompare || s.Compare == store.CompareAfter:
			return header, components.ImageFrame(after, after == nil)
		case s.Compare == store.CompareSideBySide:
			return header, sideBySide(before, after)
		}
		return header, st.compare.View(before, after)
	}
	if len(inputs) > 0 {
		return st.toolbar.View(fmt.Sprintf("Input · %d image(s)", len(inputs)), "Ready to run", none, false), inputGallery(s, inputs)
	}
	return nil, components.EmptyState("flame", "Your images appear here",
		"Write a prompt and press Generate. Drop an image anywhere on the form to edit it.", nil)
}

func first(p []string) string {
	if len(p) == 0 {
		return ""
	}
	return p[0]
}

func (st *stage) frame(body, header giode.Element, footer ...giode.Element) giode.Element {
	kids := []giode.Element{}
	if header != nil {
		kids = append(kids, header)
	}
	kids = append(kids, giode.Box(giode.Styles{FlexGrow: 1, Width: -1, BorderRadius: theme.RadiusXL, Background: theme.Stage,
		Padding: giode.UniformInset(16), BorderColor: theme.Border, BorderWidth: 1}, body))
	kids = append(kids, footer...)
	return giode.Stack(giode.Styles{Width: -1, Height: -1, Gap: theme.Gap3, Padding: giode.UniformInset(18), Background: theme.Bg}, kids...)
}
