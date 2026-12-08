package settings

import (
	"os"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// downloadsSection sets where model downloads go, the Hugging Face token
// for gated models, and connections per file.
type downloadsSection struct {
	s           *store.Store
	folder      *giode.ButtonElement
	token       *giode.InputElement
	saveToken   *giode.ButtonElement
	connections *giode.NumberInputElement
}

func newDownloadsSection(s *store.Store) *downloadsSection {
	d := &downloadsSection{s: s}
	d.folder = components.NewButton(components.ButtonSecondary, "Change…", "folder-open", func() {
		s.PickFolder("Where should model downloads go?", s.SetModelsFolder)
	})
	d.token = giode.Input.Text("hf_…", theme.Field().With(giode.Styles{Width: 260})).Password(true)
	d.saveToken = components.NewButton(components.ButtonSecondary, "Save", "lock", func() {
		s.SetHFToken(d.token.Text())
		d.token.SetText("")
		s.Toast(giode.ToastSuccess, "Hugging Face token saved in the system's credential store")
	})
	d.connections = giode.Input.Number(float64(max(s.Settings.DownloadConnections, 4)), theme.Field().With(giode.Styles{Width: 120})).
		Decimals(0).Range(1, 16).Step(1).OnChange(func(v float64) {
		s.Settings.DownloadConnections = int(v)
		s.Downloads.Connections = int(v)
		s.SaveSettings()
	})
	return d
}

func (d *downloadsSection) View() giode.Element {
	s := d.s
	tokenDesc := "For gated or private models (accept the model's license on huggingface.co first). Sent to huggingface.co only." //nolint:gosec // G101: help text, not a credential
	if s.HasHFToken() {
		tokenDesc = "A token is saved. Enter a new one to replace it, or save an empty field to remove it."
	}
	return components.Section("Downloads", nil,
		settingRow("Models folder", s.Settings.ModelsFolder+" — files from download links go here, in ComfyUI's folder layout",
			giode.Row(giode.Styles{Gap: 8},
				components.TextLink("settings", "openmodels", "Open", func() {
					if err := os.MkdirAll(s.Settings.ModelsFolder, 0o755); err != nil {
						s.Error(err)
						return
					}
					s.Error(store.OpenFolder(s.Settings.ModelsFolder))
				}), d.folder)),
		settingRow("Hugging Face token", tokenDesc, giode.Row(giode.Styles{Gap: 8, Align: giode.AlignCenter}, d.token, d.saveToken)),
		settingRow("Connections per file", "More connections are faster on fast links; resumed downloads keep their own split.", d.connections),
	)
}
