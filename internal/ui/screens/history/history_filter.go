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

// Keep the user's filter when returning from another screen. An active
// model change still takes the user to that model's own history.
func (sc *Screen) focus(manifestID string) {
	sc.syncFilter()
	if sc.activeModel != manifestID {
		sc.activeModel = manifestID
		sc.filter.SetSelected(slices.Index(sc.ids, manifestID) + 1)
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
	for path := range sc.selection.checked {
		sc.selection.checked[path] = false
	}
	for i := range h.Entries {
		path := h.Entries[i].Path
		if _, ok := sc.selection.checked[path]; ok {
			sc.selection.checked[path] = true
		}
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
	sc.selection.paths = slices.DeleteFunc(sc.selection.paths, func(path string) bool {
		if sc.selection.checked[path] {
			return false
		}
		delete(sc.selection.checked, path)
		return true
	})
	for _, idx := range sc.indexes {
		slices.Reverse(idx)
	}
	for id := range sc.grids {
		if len(sc.indexes[id]) == 0 {
			delete(sc.grids, id)
		}
	}
	sc.filter.SetOptions(names...)
	sc.filter.SetSelected(slices.Index(sc.ids, selected) + 1)
}
