package fields

import (
	"reflect"
	"testing"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/store"
)

func TestDropLoRAKeepsSettings(t *testing.T) {
	a := jobs.LoRAValue{ID: "a", Enabled: true, Strength: 0.6, TriggerWords: []string{"a"}}
	b := jobs.LoRAValue{Path: "b.gguf", Strength: 0.4}
	c := jobs.LoRAValue{ID: "c", Enabled: true, Strength: 1}
	original := []jobs.LoRAValue{a, b, c}
	form := &store.Form{Values: jobs.Values{"stack": original}}
	f := &loraStackField{c: Ctx{F: form, In: manifest.Input{ID: "stack"}}}
	f.move(0, 3)
	if !reflect.DeepEqual(f.list(), []jobs.LoRAValue{b, c, a}) || form.Rev != 1 {
		t.Fatalf("unexpected LoRA order after drop %+v", f.list())
	}
	if !reflect.DeepEqual(original, []jobs.LoRAValue{a, b, c}) {
		t.Fatal("moving a LoRA mutated the original values")
	}
	f.move(1, 2)
	if form.Rev != 1 {
		t.Fatal("dropping in place rebuilt the stack")
	}
}
