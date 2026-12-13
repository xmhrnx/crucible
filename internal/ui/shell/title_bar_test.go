package shell

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/appinfo"
	"crucible/internal/ui/store"
)

func TestWindowsOwnsEntireCaption(t *testing.T) {
	frame := WindowFrame(giode.PlatformWindows)
	if frame.ContentUnderTitleBar {
		t.Fatal("Windows must own the caption and button hit tests")
	}
	app := giode.New(giode.Config{NativeFrame: frame})
	s := &store.Store{App: app, Screen: store.ScreenRun}
	bar := NewTitleBar(s)
	defer elements.SetCaptionButtons(elements.CaptionButtons())

	// Even stale button bounds during maximize, DPI changes and restore
	// must never cause a second title row in the client area.
	for _, tc := range []struct {
		scale   float32
		buttons image.Rectangle
	}{
		{1, image.Rect(654, 0, 800, 29)},
		{1, image.Rect(656, 0, 800, 22)},
		{1.5, image.Rect(584, 0, 800, 33)},
		{1, image.Rectangle{}},
	} {
		elements.SetCaptionButtons(tc.buttons)
		elements.BeginFrame()
		gtx := layout.Context{
			Ops:         new(op.Ops),
			Metric:      unit.Metric{PxPerDp: tc.scale, PxPerSp: tc.scale},
			Constraints: layout.Constraints{Max: image.Pt(800, 400)},
		}
		got := bar.View().Layout(gtx).Size.Y
		elements.EndFrame()
		if got != 0 {
			t.Errorf("buttons %v: unexpected %dpx client caption", tc.buttons, got)
		}
	}
	if got := app.Title(); got != "Create — "+appinfo.Name {
		t.Errorf("native title = %q", got)
	}
	s.Screen = store.ScreenSettings
	bar.View()
	if got := app.Title(); got != "Settings — "+appinfo.Name {
		t.Errorf("native title after navigation = %q", got)
	}
}

func TestMacKeepsInWindowTitle(t *testing.T) {
	app := giode.New(giode.Config{NativeFrame: WindowFrame(giode.PlatformMacOS)})
	bar := NewTitleBar(&store.Store{App: app, Screen: store.ScreenRun})
	if bar.bar == nil || bar.View() != bar.bar {
		t.Fatal("missing title beside macOS traffic lights")
	}
}
