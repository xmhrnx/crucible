package editor

import (
	"os"
	"testing"
	"time"

	"crucible/internal/ui/store"
)

func TestEditorAutosave(t *testing.T) {
	sc := testEditor(t)
	path := sc.s.Active
	original := string(sc.s.Entry(path).Doc.Raw)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatalf("wrong manifest on disk (%d bytes, want %d): %v", len(b), len(want), err)
		}
	}
	write(original)
	posted := make(chan func(), 3)
	sc.post = func(f func()) { posted <- f }
	next := func() func() {
		t.Helper()
		select {
		case f := <-posted:
			return f
		case <-time.After(4 * time.Second):
			t.Fatal("no autosave posted")
			return nil
		}
	}
	sc.s.Go(store.ScreenEditor)
	for _, n := range layoutEditor(sc, editorWidth) {
		if n.Label == "Save" {
			t.Fatal("manual save still visible")
		}
	}
	d := sc.cur
	d.M.Name = "First"
	d.Changed()
	stale := next()
	d.M.Name = "Second"
	d.Changed()
	stale()
	check(original)
	next()()
	check(d.JSON)
	if d.Dirty() || sc.s.ActiveEntry().Doc.Manifest.Name != "Second" || sc.draft() != d {
		t.Fatal("autosave did not publish the change in place")
	}
	saved := d.JSON
	for _, invalid := range []string{"{", "null", saved + "{}", saved + "!"} {
		d.SetJSON(invalid)
		if d.ParseErr == nil || d.timer != nil {
			t.Fatal("scheduled invalid JSON")
		}
		if err := sc.Flush(); err != nil {
			t.Fatal(err)
		}
		check(saved)
	}
	raw := "\n\t" + saved
	d.SetJSON(raw)
	sc.s.Go(store.ScreenRun)
	check(raw)
	if d.timer != nil || d.Dirty() {
		t.Fatal("pending save after leaving editor")
	}
	d.SetJSON(saved)
	write(original)
	if sc.Flush() == nil || d.saveErr == nil || !d.Dirty() {
		t.Fatal("missing conflict warning")
	}
	check(original)
}
