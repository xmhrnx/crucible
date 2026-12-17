package editor

import (
	"slices"
	"testing"

	"crucible/internal/manifest"
)

func TestMoveDraftRows(t *testing.T) {
	doc, err := manifest.Load("../../../../examples/chroma.json")
	if err != nil {
		t.Fatal(err)
	}
	d := NewDraft(doc)
	first := d.M.Inputs[0].ID
	d.openInputs()[0] = true
	n := len(d.M.Inputs)
	d.moveInput(0, n)
	if d.M.Inputs[n-1].ID != first || !d.expanded[n-1] || d.expanded[0] || !d.Dirty() {
		t.Fatal("moving an input must move its expanded state and mark the draft dirty")
	}
	d.moveInput(n-1, 0)
	if d.M.Inputs[0].ID != first || !d.expanded[0] || d.Dirty() {
		t.Fatal("returning an input to the start should restore the draft")
	}
	d.M.Components.LoRAs = []manifest.LoRA{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	d.M.Presets = []manifest.Preset{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	d.moveLoRA(2, 0)
	d.movePreset(0, 3)
	saved, err := manifest.Parse([]byte(d.JSON))
	if err != nil {
		t.Fatal(err)
	}
	var ids, names []string
	for _, l := range saved.Components.LoRAs {
		ids = append(ids, l.ID)
	}
	for _, preset := range saved.Presets {
		names = append(names, preset.Name)
	}
	if !slices.Equal(ids, []string{"c", "a", "b"}) || !slices.Equal(names, []string{"b", "c", "a"}) {
		t.Fatalf("unexpected encoded order %v, %v", ids, names)
	}
	rev := d.Rev
	d.moveInput(1, 2)
	d.movePreset(2, 2)
	d.moveLoRA(0, 1)
	if d.Rev != rev {
		t.Fatal("dropping in place rebuilt the draft")
	}
}
