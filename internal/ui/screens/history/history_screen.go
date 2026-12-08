package history

import (
	"fmt"
	"slices"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

const pageSize = 120

// Screen is the History screen.
type Screen struct {
	s      *store.Store
	filter *giode.SelectElement
	ids    []string
	scroll *giode.ScrollElement
	detail *detailDialog
	folder *giode.ButtonElement
	shown  int
}

// New builds the screen; rerun submits the restored form.
func New(s *store.Store, rerun func()) *Screen {
	sc := &Screen{s: s, shown: pageSize, detail: newDetailDialog(s, rerun)}
	sc.filter = giode.Input.Select(theme.Field().With(giode.Styles{Width: 240}), "All models").HoverColor(theme.Hover)
	sc.scroll = giode.Scroll(sc.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	sc.scroll.OnReachBottom(func() { sc.shown += pageSize })
	sc.folder = components.NewButton(components.ButtonSecondary, "Open folder", "folder-open", func() { s.OpenOutputFolder(sc.selectedManifest()) })
	s.OnHistory = sc.focus
	return sc
}

// selectedManifest is the filtered model's manifest, or nil for all
// models (whose outputs go to the default folder).
func (sc *Screen) selectedManifest() *manifest.Manifest {
	i := sc.filter.Selected()
	if i <= 0 || i-1 >= len(sc.ids) {
		return nil
	}
	for _, e := range sc.s.Entries {
		if m := e.Doc.Manifest; m != nil && m.ID == sc.ids[i-1] {
			return m
		}
	}
	return nil
}

// focus filters to one model's outputs, or all when it has none.
func (sc *Screen) focus(manifestID string) {
	sc.syncFilter()
	sc.shown = pageSize
	sc.filter.SetSelected(0)
	for i, id := range sc.ids {
		if id == manifestID {
			sc.filter.SetSelected(i + 1)
		}
	}
}

func (sc *Screen) entries() []jobs.HistoryEntry {
	want := ""
	if i := sc.filter.Selected(); i > 0 && i-1 < len(sc.ids) {
		want = sc.ids[i-1]
	}
	h := sc.s.Runner.History.Entries
	out := make([]jobs.HistoryEntry, 0, len(h))
	for _, v := range slices.Backward(h) {
		if want == "" || v.Record.ManifestID == want {
			out = append(out, v)
		}
	}
	return out
}

// syncFilter lists the models that have outputs.
func (sc *Screen) syncFilter() {
	seen := map[string]bool{}
	var ids []string
	names := []string{"All models"}
	for _, e := range sc.s.Runner.History.Entries {
		if !seen[e.Record.ManifestID] {
			seen[e.Record.ManifestID] = true
			ids = append(ids, e.Record.ManifestID)
			names = append(names, e.Record.ManifestName)
		}
	}
	if fmt.Sprint(ids) != fmt.Sprint(sc.ids) {
		sc.ids = ids
		sc.filter.SetOptions(names...)
	}
}

func (sc *Screen) content() giode.Element {
	all := sc.entries()
	if len(all) == 0 {
		return giode.Box(giode.Styles{Width: -1, Height: 480},
			components.EmptyState("images", "No outputs yet", "Everything you generate lands here, with the parameters to make it again.", nil))
	}
	n := min(len(all), sc.shown)
	tiles := make([]giode.Element, 0, n)
	for _, e := range all[:n] {
		tiles = append(tiles, historyTile(sc.s, e, sc.detail.show))
	}
	return giode.Box(giode.Styles{Width: -1, Padding: giode.Inset{Right: 24, Bottom: 24, Left: 24}},
		giode.Grid(giode.Styles{Width: -1, GridColumns: "repeat(auto-fill, minmax(180, 1fr))", Gap: theme.Gap3}, tiles...))
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	sc.syncFilter()
	n := len(sc.entries())
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("History", fmt.Sprintf("%d output%s · drop any output PNG on the window to restore its parameters", n, plural(n)), sc.folder, sc.filter),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, sc.scroll),
		sc.detail.View())
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
