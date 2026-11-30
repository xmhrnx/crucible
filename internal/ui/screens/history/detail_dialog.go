package history

import (
	"os"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// detailDialog shows one output large with its parameters and actions.
type detailDialog struct {
	s      *store.Store
	open   bool
	entry  jobs.HistoryEntry
	dialog *giode.DialogElement
	scroll *giode.ScrollElement
	rerun  *giode.ButtonElement
	send   *giode.ButtonElement
	useIn  *giode.ButtonElement
	reveal *components.IconAction
	remove *components.IconAction
	close  *components.IconAction
	json   *giode.CopyButtonElement
}

func newDetailDialog(s *store.Store, rerun func()) *detailDialog {
	d := &detailDialog{s: s}
	d.rerun = components.NewButton(components.ButtonPrimary, "Re-run", "refresh", func() {
		d.open = false
		if err := s.RestoreFromPNG(d.entry.Path); err != nil {
			s.Error(err)
			return
		}
		rerun()
	})
	d.send = components.NewButton(components.ButtonSecondary, "Send params to form", "sliders", func() {
		d.open = false
		s.Error(s.RestoreFromPNG(d.entry.Path))
	})
	d.useIn = components.NewButton(components.ButtonSecondary, "Use as input", "rotate", func() {
		d.open = false
		if err := s.RestoreFromPNG(d.entry.Path); err != nil {
			s.Error(err)
			return
		}
		if f := s.ActiveForm(); f != nil {
			iv := f.Images()
			iv.Paths, iv.Folder, iv.Mode = []string{d.entry.Path}, "", "single"
			f.SetImages(iv)
			f.Rev++
		}
	})
	d.reveal = components.NewIconAction("external", store.RevealLabel(), func() { s.Error(store.Reveal(d.entry.Path)) })
	d.remove = components.NewIconAction("trash", "Delete the file", func() {
		d.open = false
		path := d.entry.Path
		giode.AfterLayout(func() {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				s.Error(err)
				return
			}
			s.Error(s.Runner.History.Remove(path))
		})
	}).Danger()
	d.close = components.NewIconAction("x", "Close", func() { d.open = false })
	d.json = giode.CopyButton(func() string { return store.RecordJSON(d.entry.Record) })
	d.scroll = giode.Scroll(func() giode.Element { return paramList(d.entry.Record) }, giode.Styles{ScrollBar: theme.ScrollBar()})
	d.dialog = giode.Dialog(&d.open, d.content, giode.Styles{Background: theme.Surface, BorderRadius: theme.RadiusXL,
		BorderColor: theme.Border, BorderWidth: 1, Width: 1080, Height: 680}).Padding(giode.Inset{})
	return d
}

func (d *detailDialog) show(e jobs.HistoryEntry) {
	d.entry = e
	d.open = true
}

func (d *detailDialog) content() giode.Element {
	img := d.s.Images.Thumb(d.entry.Path, store.DisplaySide)
	return giode.Row(giode.Styles{Width: -1, Height: -1, Wrap: giode.WrapNoWrap},
		giode.Box(giode.Styles{FlexGrow: 1, Height: -1, Background: theme.Stage, Padding: giode.UniformInset(16)},
			components.ImageFrame(img, img == nil)),
		giode.Stack(giode.Styles{Width: 380, Height: -1, Gap: theme.Gap4, Padding: giode.UniformInset(20)},
			giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Gap: 6, Wrap: giode.WrapNoWrap},
				giode.Box(giode.Styles{FlexGrow: 1}, giode.Text("Details", theme.Title())),
				d.json, d.reveal.View(false), d.remove.View(false), d.close.View(false)),
			giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, d.scroll),
			giode.Stack(giode.Styles{Width: -1, Gap: 8}, d.rerun, d.send, d.useIn),
		))
}

func (d *detailDialog) View() giode.Element { return d.dialog }
