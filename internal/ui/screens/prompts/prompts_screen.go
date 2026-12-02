// Package prompts is the screen that gives each image of a batch its own
// prompt. It edits the form's batch image value directly; the same data
// imports from and exports to a JSON file.
package prompts

import (
	"fmt"
	"strings"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Screen is the Prompts screen.
type Screen struct {
	s       *store.Store
	scroll  *giode.ScrollElement
	back    *giode.ButtonElement
	imports *giode.ButtonElement
	exports *giode.ButtonElement
	clear   *giode.ButtonElement

	// The batch's images, listed again only when its paths or folder change.
	images []string
	err    error
	key    string
}

// New builds the screen.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s}
	sc.back = components.NewButton(components.ButtonGhost, "Back to Create", "chevron-left", func() { s.Go(store.ScreenRun) })
	sc.imports = components.NewButton(components.ButtonSecondary, "Import JSON", "upload", func() {
		if t := s.Prompts; t.Form != nil {
			s.ImportPrompts(t.Form, t.InputID)
		}
	})
	sc.exports = components.NewButton(components.ButtonSecondary, "Export JSON", "download", func() { s.ExportPrompts(s.Prompts.Image()) })
	sc.clear = components.NewButton(components.ButtonGhost, "Clear prompts", "trash", func() {
		t := s.Prompts
		if t.Form == nil {
			return
		}
		iv := t.Image()
		iv.PerImage = nil
		t.Form.Set(t.InputID, iv)
		s.Prompts.Rev++
	})
	sc.scroll = giode.Scroll(sc.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return sc
}

// refresh lists the batch's images again when its value changed.
func (sc *Screen) refresh(iv jobs.ImageValue) {
	key := fmt.Sprintf("%s|%s|%v|%s", iv.Folder, iv.Glob, iv.Recursive, strings.Join(iv.Paths, "\x00"))
	if key == sc.key {
		return
	}
	sc.key = key
	sc.images, sc.err = jobs.BatchImages(iv)
}

func (sc *Screen) content() giode.Element {
	t := sc.s.Prompts
	if t.Form == nil {
		return empty("Open this from a batch image input on the Create screen.")
	}
	if sc.err != nil || len(sc.images) == 0 {
		return empty("Add images to the batch first: pick files or a folder in the image input, or import a prompts JSON.")
	}
	formPrompt := formText(t.Form, "prompt")
	formNegative := formText(t.Form, "negative_prompt")
	withNegative := hasInput(t.Form, "negative_prompt")
	rows := make([]giode.Element, 0, len(sc.images)*2)
	for i, p := range sc.images {
		row := giode.Keyed("promptrow", fmt.Sprintf("%s|%s|%d|%s", t.Form.Path, t.InputID, t.Rev, p), func() *promptRow {
			return newPromptRow(sc.s, p, withNegative)
		})
		if i > 0 {
			rows = append(rows, giode.Box(giode.Styles{Width: -1, Height: 1, Background: theme.Border}))
		}
		rows = append(rows, row.View(i, formPrompt, formNegative))
	}
	help := giode.Text("Each image runs as its own job with the prompt written here; an empty box uses the form's. "+
		"Export saves this list as JSON (paths relative to the file) to edit elsewhere; Import reads one back.", theme.Caption())
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap4, Padding: giode.Inset{Right: 24, Bottom: 24, Left: 24}, MaxWidth: 980},
		help, giode.Box(theme.Card().With(giode.Styles{Width: -1}), rows...))
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	t := sc.s.Prompts
	sub := ""
	if t.Form != nil {
		iv := t.Image()
		sc.refresh(iv)
		own := 0
		for _, p := range sc.images {
			if o, ok := iv.PerImage[p]; ok && !o.IsZero() {
				own++
			}
		}
		sub = fmt.Sprintf("%s · %d images · %d with their own prompt", t.Form.Manifest.Name, len(sc.images), own)
		sc.clear.Disabled(own == 0)
		sc.exports.Disabled(len(sc.images) == 0)
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("Prompts per image", sub, sc.back, sc.clear, sc.imports, sc.exports),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, sc.scroll))
}

func empty(msg string) giode.Element {
	return giode.Box(giode.Styles{Width: -1, Padding: giode.UniformInset(24)}, giode.Text(msg, theme.Caption()))
}

// formText is the form's value for the text input bound to a parameter.
func formText(f *store.Form, bind string) string {
	for _, in := range f.Manifest.Inputs {
		if in.Bind.First() == bind {
			s, _ := f.Values[in.ID].(string)
			return s
		}
	}
	if s, ok := f.Manifest.Fixed[bind].(string); ok {
		return s
	}
	return ""
}

func hasInput(f *store.Form, bind string) bool {
	for _, in := range f.Manifest.Inputs {
		if in.Bind.First() == bind {
			return true
		}
	}
	return false
}
