package components

import (
	"image"
	"strconv"
	"testing"

	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"
)

func renderComponents(view giode.Element, width, height int, scale float32) []giode.SemanticNode {
	size := image.Pt(width, height)
	elements.BeginSemantics()
	giode.Frame(giode.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Constraints: giode.Constraints{Max: size},
	}, view)
	return elements.EndSemantics()
}

func TestProgressIndicator(t *testing.T) {
	for _, tc := range []struct {
		fraction float64
		want     string
	}{{-0.1, "0%"}, {0.25, "25%"}, {1.1, "100%"}} {
		nodes := renderComponents(ProgressBar("Download", tc.fraction, 6), 200, 100, 2)
		found := false
		for _, node := range nodes {
			if node.Kind == giode.SemanticProgress {
				found = true
				if node.Label != "Download" || node.Value != tc.want || node.Bounds.Size() != image.Pt(200, 12) {
					t.Errorf("fraction %g: %q %q %v", tc.fraction, node.Label, node.Value, node.Bounds)
				}
			}
		}
		if !found {
			t.Fatal("missing progress indicator")
		}
	}
}

func TestLazyGridResizesWithoutBuildingEntireBatch(t *testing.T) {
	items := 10000
	built := 0
	grid := NewLazyGrid(func() int { return items }, func(i int) any { return i }, func(i int) giode.Element {
		if i >= items {
			t.Fatalf("requested item %d of %d", i, items)
		}
		built++
		return ProgressBar(strconv.Itoa(i), 0.5, 6)
	}, 84, 104, 8)
	for _, tc := range []struct {
		width int
		scale float32
		cols  int
	}{{175, 1, 1}, {176, 1, 2}, {268, 1, 3}, {352, 2, 2}, {402, 1.5, 3}, {84, 1, 1}} {
		built = 0
		nodes := renderComponents(grid, tc.width, 210, tc.scale)
		firstRow := 0
		for _, node := range nodes {
			if node.Kind == giode.SemanticProgress && node.Bounds.Min.Y < 104 {
				firstRow++
			}
		}
		if firstRow != tc.cols || built > 50 {
			t.Errorf("%d px at %g: %d columns, want %d, built %d cells", tc.width, tc.scale, firstRow, tc.cols, built)
		}
	}
	for _, items = range []int{4, 0, 1} {
		built = 0
		renderComponents(grid, 268, 300, 1)
		if built != items {
			t.Errorf("built %d of %d cells", built, items)
		}
	}
}
