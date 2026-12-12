package history

import (
	"slices"

	"crucible/internal/manifest"
)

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

func (sc *Screen) selectedID() string {
	if i := sc.filter.Selected(); i > 0 && i <= len(sc.ids) {
		return sc.ids[i-1]
	}
	return ""
}

func (sc *Screen) entries() []int {
	return sc.indexes[sc.selectedID()]
}

// Index history once per change. Frames only look up the selected model,
// without copying every output record to count or display a page.
func (sc *Screen) syncFilter() {
	h := sc.s.Runner.History
	if sc.indexes != nil && sc.revision == h.Revision() {
		return
	}
	selected := sc.selectedID()
	sc.revision = h.Revision()
	sc.ids = sc.ids[:0]
	sc.indexes = map[string][]int{"": make([]int, 0, len(h.Entries))}
	names := []string{"All models"}
	for i := range h.Entries {
		id := h.Entries[i].Record.ManifestID
		sc.indexes[""] = append(sc.indexes[""], i)
		if id == "" {
			continue
		}
		if _, ok := sc.indexes[id]; !ok {
			sc.ids = append(sc.ids, id)
			names = append(names, h.Entries[i].Record.ManifestName)
		}
		sc.indexes[id] = append(sc.indexes[id], i)
	}
	for _, idx := range sc.indexes {
		slices.Reverse(idx)
	}
	sc.filter.SetOptions(names...)
	sc.filter.SetSelected(slices.Index(sc.ids, selected) + 1)
}
