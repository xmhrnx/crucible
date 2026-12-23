package history

import (
	"fmt"
	"slices"

	"github.com/xmhrnx/giode/v2"
)

// Keep check order independent of grid indexes, which shift with every output.
type selection struct {
	model   string
	paths   []string
	checked map[string]bool
}

func (sel *selection) set(path string, checked bool) {
	if sel.checked[path] == checked {
		return
	}
	if checked {
		if sel.checked == nil {
			sel.checked = make(map[string]bool)
		}
		sel.checked[path] = true
		sel.paths = append(sel.paths, path)
	} else {
		delete(sel.checked, path)
		i := slices.Index(sel.paths, path)
		sel.paths = slices.Delete(sel.paths, i, i+1)
	}
}

func (sc *Screen) clearSelection() { sc.selection = selection{model: sc.selectedID()} }

func (sc *Screen) selectAll() {
	for _, i := range sc.entries() {
		sc.selection.set(sc.s.Runner.History.Entries[i].Path, true)
	}
}

func (sc *Screen) useSelection() {
	if err := sc.s.UseAsInputs(sc.selection.paths); err != nil {
		sc.s.Error(err)
		return
	}
	sc.clearSelection()
}

func (sc *Screen) deleteSelection() {
	paths := slices.Clone(sc.selection.paths)
	title := fmt.Sprintf("Delete %d output%s?", len(paths), plural(len(paths)))
	sc.confirm.Ask(title, "This permanently deletes the selected files from disk and removes them from history.", "Delete", func() {
		giode.AfterLayout(func() { sc.s.Error(sc.s.DeleteOutputs(paths)) })
	})
}
