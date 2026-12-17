package settings

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/appupdate"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

func TestUpdateControls(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	if err := theme.RegisterIcons(); err != nil {
		t.Fatal(err)
	}
	u := newUpdateSection(&store.Store{})
	check := func(want, hidden string) {
		t.Helper()
		elements.BeginFrame()
		defer elements.EndFrame()
		elements.BeginSemantics()
		u.View().Layout(layout.Context{
			Ops: new(op.Ops), Now: time.Now(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(640, 420)},
		})
		var labels []string
		for _, n := range elements.EndSemantics() {
			labels = append(labels, n.Label)
		}
		if !slices.Contains(labels, want) || slices.Contains(labels, hidden) {
			t.Errorf("want %q without %q, got %v", want, hidden, labels)
		}
	}
	file := appupdate.File{Name: "installer.deb", Size: 12e6}
	u.offer([]appupdate.File{file, {Name: "installer.rpm", Size: 11e6}})
	check("Download DEB · 12 MB", "Cancel")
	check("Download RPM · 11 MB", "Open installer")
	u.file, u.done, u.cancel = file, 3e6, func() {}
	check("Cancel", "Download DEB · 12 MB")
	u.cancel = nil
	check("Download DEB · 12 MB", "Cancel")
	u.offers, u.path = nil, "installer.deb"
	check("Open installer", "Download DEB · 12 MB")
	u.file.Name, u.path = "Crucible.exe", "Crucible.exe"
	check(store.RevealLabel(), "Open installer")
}
