// Package downloads is the Downloads screen: model files being fetched.
package downloads

import (
	"fmt"
	"os"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/download"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Screen is the Downloads screen.
type Screen struct {
	s      *store.Store
	scroll *giode.ScrollElement
	clear  *giode.ButtonElement
	folder *giode.ButtonElement
}

// New builds the screen.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s}
	sc.clear = components.NewButton(components.ButtonGhost, "Clear finished", "trash", func() { giode.AfterLayout(s.Downloads.ClearFinished) })
	sc.folder = components.NewButton(components.ButtonSecondary, "Models folder", "folder-open", func() {
		if err := os.MkdirAll(s.Settings.ModelsFolder, 0o755); err != nil {
			s.Error(err)
			return
		}
		s.Error(store.OpenFolder(s.Settings.ModelsFolder))
	})
	sc.scroll = giode.Scroll(sc.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return sc
}

func (sc *Screen) content() giode.Element {
	tasks := sc.s.Downloads.Tasks
	if len(tasks) == 0 {
		return giode.Box(giode.Styles{Width: -1, Height: 420},
			components.EmptyState("download", "No downloads", "Manifests with download links fetch their missing files from the Create screen.", nil))
	}
	rows := make([]giode.Element, 0, len(tasks))
	for _, t := range tasks {
		r := giode.Keyed("dlrow", t, func() *downloadRow { return newDownloadRow(sc.s, t) })
		rows = append(rows, r.View())
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap2, MaxWidth: 980, Padding: giode.Inset{Right: 24, Bottom: 24, Left: 24}}, rows...)
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	d := sc.s.Downloads
	var done, total int64
	for _, t := range d.Tasks {
		if t.State != download.Canceled {
			done += t.Done
			total += t.Total
		}
	}
	sub := fmt.Sprintf("Saved to %s", sc.s.Settings.ModelsFolder)
	if n := d.Running(); n > 0 {
		sub = fmt.Sprintf("%d active · %s of %s · resumes after a restart", n, store.FormatBytes(done), store.FormatBytes(total))
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("Downloads", sub, sc.folder, sc.clear),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, sc.scroll))
}
