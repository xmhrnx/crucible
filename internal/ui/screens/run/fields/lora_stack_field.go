package fields

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// loraStackField is the list of LoRAs for a job.
type loraStackField struct {
	c       Ctx
	add     *giode.ButtonElement
	menu    *giode.MenuElement
	trigger giode.Element
	menuSig string
}

func newLoRAStackField(c Ctx) Field {
	f := &loraStackField{c: c, menu: giode.Menu()}
	f.add = components.NewButton(components.ButtonGhost, "Add LoRA", "plus", func() {})
	f.trigger = f.menu.Trigger(f.add)
	return f
}

func (f *loraStackField) list() []jobs.LoRAValue {
	l, _ := f.c.F.Values[f.c.In.ID].([]jobs.LoRAValue)
	return l
}

func (f *loraStackField) setList(l []jobs.LoRAValue) { f.c.F.Set(f.c.In.ID, l) }

func (f *loraStackField) strengthRange() manifest.NumericRange {
	r := manifest.NumericRange{Min: -2, Max: 2, Step: 0.05}
	if s := f.c.In.StrengthRange; s != nil {
		r.Min, r.Max = s.Min, s.Max
		if s.Step > 0 {
			r.Step = s.Step
		}
	}
	return r
}

func (f *loraStackField) has(id string) bool {
	for _, l := range f.list() {
		if l.ID == id && id != "" {
			return true
		}
	}
	return false
}

func (f *loraStackField) note(id string) string {
	for _, l := range f.c.F.Manifest.Components.LoRAs {
		if l.ID == id {
			return l.Notes
		}
	}
	return ""
}

// syncMenu rebuilds the add menu when the stack changes.
func (f *loraStackField) syncMenu() {
	sig := fmt.Sprint(len(f.list()), f.list())
	if sig == f.menuSig {
		return
	}
	f.menuSig = sig
	f.menu.Clear()
	if f.c.In.AllowsManifestLoRAs() {
		for _, l := range f.c.F.Manifest.Components.LoRAs {
			if f.has(l.ID) {
				continue
			}
			f.menu.Item(loraName(l), func() { f.append(jobs.ManifestLoRA(l, l.Strength())) })
		}
	}
	if f.c.In.AllowExternal {
		f.menu.Separator().Item("From file…", func() {
			f.c.S.PickFiles([]string{"safetensors", "gguf"}, true, func(paths []string) {
				for _, p := range paths {
					f.append(jobs.LoRAValue{Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Path: p, Strength: 1, Enabled: true})
				}
			})
		})
	}
}

func loraName(l manifest.LoRA) string {
	if l.Name != "" {
		return l.Name
	}
	return l.ID
}

func (f *loraStackField) append(l jobs.LoRAValue) {
	list := f.list()
	if len(list) >= f.c.In.LoRALimit() {
		f.c.S.Toast(giode.ToastWarning, "At most %d LoRAs", f.c.In.LoRALimit())
		return
	}
	f.setList(append(list, l))
	f.c.F.Rev++
}

func (f *loraStackField) removeAt(i int) {
	giode.AfterLayout(func() {
		list := f.list()
		if i < len(list) {
			f.setList(append(append([]jobs.LoRAValue{}, list[:i]...), list[i+1:]...))
			f.c.F.Rev++
		}
	})
}

// move swaps the LoRA at i with its neighbour by delta (-1 up, 1 down).
// The order is the order the engine applies them in.
func (f *loraStackField) move(i, delta int) {
	giode.AfterLayout(func() {
		list := append([]jobs.LoRAValue{}, f.list()...)
		j := i + delta
		if i < 0 || j < 0 || i >= len(list) || j >= len(list) {
			return
		}
		list[i], list[j] = list[j], list[i]
		f.setList(list)
		f.c.F.Rev++
	})
}

// insertTrigger appends a trigger word to the prompt.
func (f *loraStackField) insertTrigger(word string) {
	for _, in := range f.c.F.Manifest.Inputs {
		if in.Bind.First() != "prompt" {
			continue
		}
		cur, _ := f.c.F.Values[in.ID].(string)
		if strings.Contains(cur, word) {
			return
		}
		if cur = strings.TrimRight(cur, " ,"); cur != "" {
			cur += ", "
		}
		f.c.F.Values[in.ID] = cur + word
		f.c.F.Rev++
		return
	}
}

func (f *loraStackField) View() giode.Element {
	list := f.list()
	rows := make([]giode.Element, 0, len(list)+1)
	for i := range list {
		row := giode.Keyed("lorarow", fmt.Sprint(f.c.F.Path, f.c.F.Rev, i), func() *loraRow { return newLoRARow(f, i) })
		rows = append(rows, row.View())
	}
	if len(list) == 0 {
		rows = append(rows, giode.Text("No LoRAs. Add one from the manifest or a file.", theme.Caption()))
	}
	canAdd := len(list) < f.c.In.LoRALimit() && (f.c.In.AllowExternal || len(f.c.F.Manifest.Components.LoRAs) > len(list))
	extra := []giode.Element{giode.Text(fmt.Sprintf("%d / %d", len(list), f.c.In.LoRALimit()), giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle})}
	if canAdd {
		f.syncMenu()
		rows = append(rows, f.trigger, f.menu)
	}
	return frame(f.c, giode.Stack(giode.Styles{Gap: theme.Gap2, Width: -1}, rows...), extra...)
}
