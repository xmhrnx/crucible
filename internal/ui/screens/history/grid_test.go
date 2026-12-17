package history

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

func drawHistory(sc *Screen) {
	giode.Frame(layout.Context{
		Ops: new(op.Ops), Now: time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1024, 720)),
	}, sc.View())
}

// Empty paths isolate frame construction and layout from file I/O.
func BenchmarkHistoryFrame(b *testing.B) {
	giode.UseGofont()
	theme.Apply("dark")
	h := &jobs.History{Entries: make([]jobs.HistoryEntry, 10000)}
	sc := New(&store.Store{Runner: &jobs.Runner{History: h}, Images: store.NewImageCache(nil, 300)}, nil)

	drawHistory(sc)
	for b.Loop() {
		drawHistory(sc)
	}
}

func TestHistoryKeepsScrollPerFilter(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	h := &jobs.History{Entries: make([]jobs.HistoryEntry, 10000)}
	for i := range h.Entries {
		h.Entries[i].Record.ManifestID = "model"
		h.Entries[i].Record.ManifestName = "Model"
	}
	s := &store.Store{Runner: &jobs.Runner{History: h}, Images: store.NewImageCache(nil, 300)}
	sc := New(s, nil)
	s.Go(store.ScreenHistory)
	drawHistory(sc)
	all := sc.grids[""]
	all.ScrollToIndex(8100, giode.ScrollAlignStart)
	drawHistory(sc)
	all.ScrollBy(0, 43)
	drawHistory(sc)
	_, offset := all.ScrollOffset()
	first, last := all.VisibleRange()
	if first < 8000 || last-first > 40 || offset <= 0 {
		t.Fatalf("unexpected visible range %d..%d at offset %f", first, last, offset)
	}

	sc.filter.SetSelected(1)
	drawHistory(sc)
	grid := sc.grids["model"]
	grid.ScrollToIndex(3500, giode.ScrollAlignStart)
	drawHistory(sc)
	_, filtered := grid.ScrollOffset()
	s.Go(store.ScreenRun)
	s.Go(store.ScreenHistory)
	drawHistory(sc)
	if _, y := sc.grids["model"].ScrollOffset(); sc.selectedID() != "model" || y != filtered || filtered == offset {
		t.Fatalf("returning to history selected %q at %f, want model at %f", sc.selectedID(), y, filtered)
	}
	sc.filter.SetSelected(0)
	drawHistory(sc)
	if _, y := sc.grids[""].ScrollOffset(); y != offset {
		t.Fatalf("all models offset = %f, want %f", y, offset)
	}
}

func TestHistoryDecodesVisibleTilesOnly(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	dir := t.TempDir()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	h := &jobs.History{Entries: make([]jobs.HistoryEntry, 600)}
	for i := range h.Entries {
		path := filepath.Join(dir, strconv.Itoa(i)+".png")
		h.Entries[i].Path = path
		if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan func(), len(h.Entries))
	cache := store.NewImageCache(func(fn func()) { done <- fn }, 64)
	sc := New(&store.Store{Runner: &jobs.Runner{History: h}, Images: cache}, nil)
	drawHistory(sc)
	grid := sc.grids[""]
	for _, index := range []int{0, 230, 490, 599} {
		grid.ScrollToIndex(index, giode.ScrollAlignStart)
		drawHistory(sc)
		first, last := grid.VisibleRange()
		count := last - first + 1
		if first > index || last < index || count > 40 || len(sc.visible) != count {
			t.Fatalf("jump to %d built %d tiles, range %d..%d", index, len(sc.visible), first, last)
		}
		timeout := time.After(5 * time.Second)
		for range count {
			select {
			case fn := <-done:
				fn()
			case <-timeout:
				t.Fatalf("stalled waiting for thumbnails at %d", index)
			}
		}
		for range 3 {
			drawHistory(sc)
			for i := first; i <= last; i++ {
				path := h.Entries[len(h.Entries)-1-i].Path
				if cache.Thumb(path, historyThumbSide) == nil {
					t.Fatalf("visible thumbnail %d missing or evicted", i)
				}
			}
		}
	}
	if len(done) != 0 {
		t.Fatal("unexpected extra decodes")
	}
}
