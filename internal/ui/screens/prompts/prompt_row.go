package prompts

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

const thumbSide = 112

// promptRow is one batch image with its own prompt (and negative prompt
// when the model has one). Empty boxes keep the form's.
type promptRow struct {
	s        *store.Store
	path     string
	prompt   *giode.InputElement
	negative *giode.InputElement
}

func newPromptRow(s *store.Store, path string, withNegative bool) *promptRow {
	r := &promptRow{s: s, path: path}
	o := s.Prompts.Image().PerImage[path]
	r.prompt = giode.Input.Text("", theme.Field()).OnChange(func(v string) {
		r.update(func(o *jobs.ImageOverride) { o.Prompt = v })
	})
	r.prompt.Lines(3, 3)
	r.prompt.SetText(o.Prompt)
	r.prompt.SetCaret(0)
	if withNegative {
		r.negative = giode.Input.Text("", theme.Field()).OnChange(func(v string) {
			r.update(func(o *jobs.ImageOverride) { o.NegativePrompt = v })
		})
		r.negative.SetText(o.NegativePrompt)
		r.negative.SetCaret(0)
	}
	return r
}

// update changes this image's override, keeping what it doesn't touch.
func (r *promptRow) update(change func(*jobs.ImageOverride)) {
	t := r.s.Prompts
	o := t.Image().PerImage[r.path]
	change(&o)
	t.SetOverride(r.path, o)
}

// View lays the row out; formPrompt and formNegative are the form's,
// shown where the image has none of its own.
func (r *promptRow) View(index int, formPrompt, formNegative string) giode.Element {
	img := r.s.Images.Thumb(r.path, 256)
	badge := giode.Box(giode.Styles{Position: giode.PositionAbsolute, Top: 4, Left: 4, Padding: giode.SymmetricInset(6, 1),
		BorderRadius: 4, Background: "#000000aa"},
		giode.Text(strconv.Itoa(index+1), giode.Styles{FontSize: theme.SizeXS, Color: "#ffffff", FontWeight: giode.FontWeightSemiBold}))
	thumb := giode.Stack(giode.Styles{Width: thumbSide, Gap: 4},
		giode.Box(giode.Styles{Width: thumbSide, Height: thumbSide, BorderRadius: theme.RadiusMD, Overflow: giode.OverflowHidden,
			Background: theme.Sunken, BorderColor: theme.Border, BorderWidth: 1},
			components.ImageFrame(img, img == nil), badge),
		giode.Text(filepath.Base(r.path), giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 2, MaxWidth: thumbSide}),
	)
	o := r.s.Prompts.Image().PerImage[r.path]
	r.prompt.Placeholder(placeholder("Prompt", formPrompt))
	fields := []giode.Element{r.prompt}
	if r.negative != nil {
		r.negative.Placeholder(placeholder("Negative prompt", formNegative))
		fields = append(fields, r.negative)
	}
	if len(o.Values) > 0 {
		ids := make([]string, 0, len(o.Values))
		for id, v := range o.Values {
			ids = append(ids, id+" = "+string(v))
		}
		sort.Strings(ids)
		fields = append(fields, giode.Text("Also sets "+strings.Join(ids, ", ")+" (from the imported file)", theme.Caption()))
	}
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap4, Wrap: giode.WrapNoWrap},
		thumb,
		giode.Stack(giode.Styles{FlexGrow: 1, Gap: theme.Gap2}, fields...))
}

// placeholder says what an empty box falls back to.
func placeholder(what, form string) string {
	form = strings.Join(strings.Fields(form), " ")
	if form == "" {
		if what == "Prompt" {
			return "No prompt: this image is skipped unless you write one here or in the form"
		}
		return what + " for this image (the form's is empty)"
	}
	if r := []rune(form); len(r) > 90 {
		form = string(r[:90]) + "…"
	}
	return "Form's " + strings.ToLower(what[:1]) + what[1:] + ": " + form
}
