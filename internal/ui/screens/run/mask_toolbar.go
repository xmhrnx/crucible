package run

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/maskpaint"
	"crucible/internal/ui/theme"
)

// maskToolbar holds the painter's tools: brush or eraser, size, feather,
// invert, undo and clear.
type maskToolbar struct {
	p       *maskPainter
	tool    *giode.SegmentedElement
	size    *giode.SliderElement
	feather *giode.SliderElement
	invert  *components.IconAction
	undo    *components.IconAction
	clear   *components.IconAction
	mask    *maskpaint.Mask
}

func newMaskToolbar(p *maskPainter) *maskToolbar {
	t := &maskToolbar{p: p}
	t.tool = giode.Input.Segmented("Brush", "Eraser").Icons(theme.Icon("brush", 14, ""), theme.Icon("eraser", 14, ""))
	t.tool.Styles(giode.Styles{Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
	slider := func() *giode.SliderElement {
		return giode.Input.Slider(giode.Styles{Color: theme.Accent, Background: theme.Border, BorderColor: theme.Text})
	}
	t.size = slider()
	t.size.SetValue(0.3)
	t.feather = slider().OnChange(func(v float32) {
		if t.mask != nil {
			t.mask.Feather = v * 0.05
			p.rev++
		}
	})
	t.invert = components.NewIconAction("invert", "Invert mask", func() {
		if t.mask != nil {
			t.mask.Invert = !t.mask.Invert
			p.rev++
		}
	})
	t.undo = components.NewIconAction("rotate", "Undo last stroke", func() {
		if t.mask != nil {
			t.mask.Undo()
			p.rev++
		}
	})
	t.clear = components.NewIconAction("trash", "Clear mask", func() {
		if t.mask != nil {
			t.mask.Clear()
			p.rev++
		}
	}).Danger()
	return t
}

func (t *maskToolbar) erasing() bool { return t.tool.Selected() == 1 }

// radius maps the size slider to 0.5%..15% of the image width.
func (t *maskToolbar) radius() float32 { return 0.005 + t.size.Value()*0.145 }

func (t *maskToolbar) View(mask *maskpaint.Mask) giode.Element {
	if mask != t.mask && mask != nil {
		t.feather.SetValue(mask.Feather / 0.05)
	}
	t.mask = mask
	label := func(s string) giode.Element {
		return giode.Text(s, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted})
	}
	fixed := func(el giode.Element) giode.Element { return giode.Box(giode.Styles{Width: 96}, el) }
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap3, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Padding: giode.SymmetricInset(12, 8),
		Background: theme.Raised, BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1},
		t.tool,
		label("Size"), fixed(t.size), giode.Text(fmt.Sprintf("%.0f%%", t.radius()*200), giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle, MinWidth: 30}),
		label("Feather"), fixed(t.feather),
		components.Spacer(),
		t.invert.View(mask != nil && mask.Invert), t.undo.View(false), t.clear.View(false),
	)
}
