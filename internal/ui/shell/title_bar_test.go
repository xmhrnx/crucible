package shell

import (
	"image"
	"runtime"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/ui/store"
)

func TestTitleBarFollowsNativeCaption(t *testing.T) {
	giode.UseGofont()
	app := giode.New(giode.Config{NativeFrame: giode.NativeFrame{ContentUnderTitleBar: true}})
	bar := NewTitleBar(&store.Store{App: app, Screen: store.ScreenRun})
	defer elements.SetCaptionButtons(elements.CaptionButtons())

	// Keep the same bar as the window moves across monitors and maximizes.
	for _, tc := range []struct {
		scale  float32
		height int
	}{
		{1, 32}, {1.25, 39}, {1.5, 47}, {2, 60},
	} {
		elements.SetCaptionButtons(image.Rect(630, 0, 800, tc.height))
		elements.BeginFrame()
		gtx := layout.Context{
			Ops:         new(op.Ops),
			Metric:      unit.Metric{PxPerDp: tc.scale, PxPerSp: tc.scale},
			Constraints: layout.Constraints{Max: image.Pt(800, 400)},
		}
		got := bar.View().Layout(gtx).Size.Y
		elements.EndFrame()
		if got != tc.height {
			t.Errorf("scale %g: title height %dpx, want %dpx", tc.scale, got, tc.height)
		}
	}
	elements.SetCaptionButtons(image.Rectangle{})
	if runtime.GOOS != "darwin" && bar.View() == bar.bar {
		t.Error("duplicate caption when the system draws the full title bar")
	}
}
