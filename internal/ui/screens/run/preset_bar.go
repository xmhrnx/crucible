package run

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// presetBar shows the manifest's presets as chips, a link that saves the
// current values as a preset (a preset's name again updates it) and a
// reset-all link.
func presetBar(s *store.Store, f *store.Form, save func()) giode.Element {
	chips := []giode.Element{}
	for i, p := range f.Manifest.Presets {
		chips = append(chips, components.Clickable("preset", f.Path+"/"+p.Name, func(giode.ClickEvent) {
			giode.AfterLayout(func() {
				v := f.Values.Clone()
				if err := jobs.ApplyPreset(f.Manifest, v, f.Manifest.Presets[i]); err != nil {
					s.Error(err)
					return
				}
				f.Replace(v)
				s.Toast(giode.ToastSuccess, "Preset “%s” applied", p.Name)
			})
		}, func(ps giode.PressState) giode.Element {
			bg, border := giode.Color(theme.Raised), giode.Color(theme.Border)
			if ps.Hovered {
				bg, border = theme.PrimarySoft, theme.Primary
			}
			return giode.Row(giode.Styles{Gap: 5, Align: giode.AlignCenter, Padding: giode.SymmetricInset(10, 5), BorderRadius: 99,
				Background: bg, BorderColor: border, BorderWidth: 1},
				theme.Icon("zap", 12, theme.Primary),
				giode.Text(p.Name, giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: theme.Text}))
		}))
	}
	return giode.Row(giode.Styles{Width: -1, Gap: 6, Align: giode.AlignCenter},
		append(chips, components.Spacer(),
			components.TextLink("savepreset", f.Path, "Save as preset", save),
			giode.Text("·", giode.Styles{FontSize: theme.SizeSM, Color: theme.Muted}),
			components.TextLink("resetall", f.Path, "Reset all", func() { giode.AfterLayout(f.ResetAll) }))...)
}
