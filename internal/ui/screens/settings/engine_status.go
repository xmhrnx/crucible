package settings

import (
	"crucible/internal/install"
	"crucible/internal/ui/store"
)

func engineStatus(engine string, c *store.EngineCheck) (string, string) {
	if c == nil || c.Checking && c.Release.Installed == "" {
		return "Checking installation…", "Install"
	}
	u := c.Release
	if u.External {
		return u.Note, "External"
	}
	if u.Installed == "" {
		if u.Note != "" {
			return u.Note, "Install"
		}
		switch engine {
		case store.EngineTorch:
			return "Not installed. Downloads several GB when first used.", "Install"
		case store.EngineMLX:
			return "Not installed. Installed when first used on Apple Silicon.", "Install"
		default:
			return "No app-managed installation. Local builds can still run.", "Install"
		}
	}
	pinned := map[string]string{store.EngineSDCpp: install.SDCppCommit, store.EngineTorch: install.TorchVersion, store.EngineMLX: install.MLXVersion}[engine]
	action := "Reinstall"
	if u.Installed != pinned {
		action = "Install default"
	}
	desc := u.Installed
	if u.Detail != "" {
		desc += " · " + u.Detail
	}
	if u.Version != "" {
		desc += " → " + u.Version + " available"
	} else if c.Err == nil && !c.Checking && u.Note == "" {
		desc += " · Up to date"
	}
	if u.Note != "" {
		desc += " · " + u.Note
	}
	if c.Previous != "" {
		desc += " · Previous " + c.Previous
	}
	if c.Err == nil && !c.Checking && !c.Checked.IsZero() {
		desc += " · Checked " + c.Checked.Local().Format("15:04")
	}
	return desc, action
}
