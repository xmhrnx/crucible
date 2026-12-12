package editor

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

func testEditor(t *testing.T) *Screen {
	t.Helper()
	giode.UseGofont()
	theme.Apply("dark")
	doc, err := manifest.Load("../../../../examples/chroma.json")
	if err != nil {
		t.Fatal(err)
	}
	doc.Path = filepath.Join(t.TempDir(), "model.json")
	s := &store.Store{Active: doc.Path, Entries: []*library.Entry{{Doc: doc}}}
	return New(s, func() {})
}

func layoutEditor(sc *Screen, width int) []elements.SemanticNode {
	elements.BeginFrame()
	defer elements.EndFrame()
	elements.BeginSemantics()
	sc.View().Layout(layout.Context{
		Ops: new(op.Ops), Now: time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(width, 580)),
	})
	return elements.EndSemantics()
}

// Test at the minimum window width, excluding the application sidebar.
const editorWidth = 1040 - theme.SidebarWidth

func TestEditorSections(t *testing.T) {
	sc := testEditor(t)
	layoutEditor(sc, editorWidth)
	d := sc.cur
	d.M.Name = "An unsaved manifest with a long name"
	d.Changed()
	before := d.JSON
	headings := []string{"GENERAL", "MODEL FILES", "LORAS", "ENGINE OPTIONS", "FORM INPUTS", "FIXED PARAMETERS", "PRESETS", "OUTPUT"}
	for i, heading := range headings {
		sc.form.scroll.ScrollTo(100)
		sc.form.sections.Choose(i)
		var visible []string
		for _, n := range layoutEditor(sc, editorWidth) {
			if n.Kind != elements.SemanticText || n.Scroll == "" {
				continue
			}
			label, _, _ := strings.Cut(n.Label, " · ")
			if slices.Contains(headings, label) {
				visible = append(visible, label)
			}
		}
		if len(visible) != 1 || visible[0] != heading {
			t.Errorf("selecting %s showed %v", heading, visible)
		}
		if sc.form.scroll.Offset() != 0 {
			t.Errorf("%s retained the previous scroll position", heading)
		}
	}
	if d.JSON != before || !d.Dirty() {
		t.Fatal("switching sections changed the draft")
	}
}

func TestEditorIssueAlignment(t *testing.T) {
	sc := testEditor(t)
	layoutEditor(sc, editorWidth)
	d := sc.cur
	d.M.Presets = []manifest.Preset{{Name: "Sample", Description: "Details"}}
	d.openInputs()[0] = true
	d.Structural()
	message := strings.Repeat("Fix this field before generating. ", 4)
	for _, tc := range []struct {
		section       int
		path          string
		first, second string
	}{
		{general, "/id", "Chroma", "chroma"},
		{presets, "/presets/0/name", "Sample", "Details"},
		{fixed, "/fixed/sample_method", "sample_method", "euler"},
		{inputs, "/inputs/0/id", "prompt", "Prompt"},
	} {
		sc.form.sections.Choose(tc.section)
		for _, width := range []int{editorWidth, 1184} {
			var baseline int
			for _, invalid := range []bool{false, true} {
				d.Issues = nil
				if invalid {
					d.Issues = manifest.Issues{{Path: tc.path, Severity: manifest.Error, Message: message}}
				}
				var first, second, problem image.Rectangle
				for _, n := range layoutEditor(sc, width) {
					if n.Label == message {
						problem = n.Bounds
					}
					if n.Kind != elements.SemanticInput && n.Kind != elements.SemanticSelect {
						continue
					}
					switch n.Value {
					case tc.first:
						first = n.Bounds
					case tc.second:
						second = n.Bounds
					}
				}
				if first.Empty() || second.Empty() || first.Min.Y != second.Min.Y {
					t.Errorf("%s width %d with error %t: unaligned controls %v and %v", tc.path, width, invalid, first, second)
				}
				if !invalid {
					baseline = first.Min.Y
					continue
				}
				if first.Min.Y != baseline || problem.Empty() || problem.Min.Y < first.Max.Y {
					t.Errorf("%s width %d: baseline %d, control %v, message %v", tc.path, width, baseline, first, problem)
				}
			}
		}
	}
}

func TestEditorIssueNavigation(t *testing.T) {
	sc := testEditor(t)
	layoutEditor(sc, editorWidth)
	for path, want := range map[string]int{
		"/tasks/0":                general,
		"/components/vae/path":    files,
		"/components/loras/0/id":  loras,
		"/inputs/1/bind":          inputs,
		"/fixed/seed":             fixed,
		"/presets/0/name":         presets,
		"/output/folder":          output,
		"/engine_options/threads": engineOptions,
	} {
		sc.tabs.SetSelected(issuesView)
		sc.showIssue(path)
		if sc.tabs.Selected() != formView || sc.cur.section != want {
			t.Errorf("wrong destination for %s", path)
		}
	}
	sc.cur.M.Inputs[1].ID = "renamed"
	if !sc.cur.openInputs()[1] {
		t.Fatal("editing an input ID collapsed its row")
	}
	sc.showIssue("/stages/0")
	if sc.tabs.Selected() != jsonView {
		t.Fatal("JSON-only issue should open JSON")
	}
}
