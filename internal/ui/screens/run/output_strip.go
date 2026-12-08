package run

import (
	"fmt"
	"strconv"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// outputStrip is the row of this model's recent outputs under the stage.
type outputStrip struct {
	s      *store.Store
	scroll *giode.ScrollElement
	path   string
	shown  string
}

func newOutputStrip(s *store.Store) *outputStrip {
	o := &outputStrip{s: s}
	o.scroll = giode.Scroll(o.content, giode.Styles{ScrollBar: theme.ScrollBar()}).Axis(giode.Horizontal)
	return o
}

func (o *outputStrip) content() giode.Element {
	entries := outputsFor(o.s, o.path, 60)
	thumbs := make([]giode.Element, 0, len(entries))
	for _, e := range entries {
		path := e.Path
		img := o.s.Images.Thumb(path, 160)
		selected := path == o.shown
		thumbs = append(thumbs, components.Clickable("strip", path, func(giode.ClickEvent) {
			o.s.Viewing = path
			o.s.Painting = false
		}, func(ps giode.PressState) giode.Element {
			border := theme.Border
			switch {
			case selected:
				border = theme.Primary
			case ps.Hovered:
				border = theme.Subtle
			}
			return giode.Box(giode.Styles{Width: 72, Height: 72, BorderRadius: theme.RadiusMD, BorderColor: border, BorderWidth: 2,
				Overflow: giode.OverflowHidden, Background: theme.Sunken},
				components.ImageFrame(img, img == nil),
				giode.Box(giode.Styles{Position: giode.PositionAbsolute, Left: 3, Bottom: 3, Padding: giode.SymmetricInset(4, 1),
					BorderRadius: 4, Background: "#000000a0"},
					giode.Text(strconv.FormatInt(e.Record.Seed, 10), giode.Styles{FontSize: 9, Color: "#ffffff"})))
		}))
	}
	return giode.Row(giode.Styles{Gap: 8, Wrap: giode.WrapNoWrap, Padding: giode.SymmetricInset(0, 4)}, thumbs...)
}

// clear empties the strip for a manifest: its outputs so far stay in
// History and on disk, only the strip forgets them.
func (o *outputStrip) clear(path string) {
	cfg := o.s.Settings
	if cfg.RecentCleared == nil {
		cfg.RecentCleared = map[string]time.Time{}
	}
	cfg.RecentCleared[path] = time.Now()
	o.s.SaveSettings()
	o.s.Viewing = ""
	o.s.Toast(giode.ToastInfo, "Cleared the recent outputs here; they're still in History")
}

// View lays the strip out for a manifest; shown is the output on stage.
func (o *outputStrip) View(path, shown string) giode.Element {
	o.path, o.shown = path, shown
	n := len(outputsFor(o.s, path, 60))
	if n == 0 {
		return components.Hidden()
	}
	var m *manifest.Manifest
	if e := o.s.Entry(path); e != nil {
		m = e.Doc.Manifest
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 6},
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(fmt.Sprintf("Recent · %d", n), theme.Overline())),
			giode.Row(giode.Styles{Gap: theme.Gap3, Align: giode.AlignCenter},
				components.TextLink("strip", "clear", "Clear", func() { o.clear(path) }),
				components.TextLink("strip", "openfolder", "Open folder", func() { o.s.OpenOutputFolder(m) }))),
		giode.Box(giode.Styles{Width: -1, Height: 84}, o.scroll))
}
