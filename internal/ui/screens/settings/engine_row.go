package settings

import (
	"fmt"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/install"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// engineRow is one installable engine: what's installed, an install or
// update button, and the install's progress.
type engineRow struct {
	s       *store.Store
	engine  string
	install *giode.ButtonElement
	cancel  *giode.ButtonElement

	desc, action string
	checked      time.Time
}

func newEngineRow(s *store.Store, engine string) *engineRow {
	return &engineRow{s: s, engine: engine,
		install: components.NewButton(components.ButtonSecondary, "Install", "download", func() { s.Install(engine) }),
		cancel:  components.NewButton(components.ButtonOutline, "Cancel", "stop", func() { s.CancelInstall(engine) }),
	}
}

// cachedStatus rereads the installed state every few seconds.
func (e *engineRow) cachedStatus() (desc, action string) {
	if time.Since(e.checked) > 2*time.Second {
		e.desc, e.action = e.status()
		e.checked = time.Now()
	}
	return e.desc, e.action
}

// status describes what is installed and whether it is current.
func (e *engineRow) status() (desc, action string) {
	if e.engine == store.EngineMLX {
		v := install.MLXInstalled()
		switch {
		case v == "":
			return "Not installed. Needed by manifests with \"backend\": \"mlx\" (Apple Silicon); installed when one runs.", "Install"
		case v != install.MLXVersion:
			return v + " · an update to " + install.MLXVersion + " is available", "Update"
		}
		return v, "Reinstall"
	}
	if e.engine == store.EngineTorch {
		v := install.TorchInstalled()
		switch {
		case v == "":
			return "Not installed. Needed by manifests with \"backend\": \"torch\"; installed when one runs. Downloads several GB.", "Install"
		case v != install.TorchVersion:
			return v + " · an update to " + install.TorchVersion + " is available", "Update"
		}
		return v, "Reinstall"
	}
	dir, backend, commit := install.SDCppInstalled()
	switch {
	case dir == "":
		return "Not installed by the app (a library from the setup scripts is used if present).", "Install"
	case commit != install.SDCppCommit:
		return fmt.Sprintf("%s (%s) · an update to %s is available", commit, backend, install.SDCppCommit), "Update"
	}
	return fmt.Sprintf("%s · %s build", commit, backend), "Reinstall"
}

func (e *engineRow) View() giode.Element {
	t := e.s.Installs[e.engine]
	desc, action := e.cachedStatus()
	control := giode.Element(e.install.Label(action))
	if t != nil && t.Running {
		control = e.cancel
	}
	rows := []giode.Element{settingRow(store.EngineName(e.engine), desc, control)}
	if t != nil {
		rows = append(rows, installProgress(t))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 6}, rows...)
}

// installProgress shows an install's step, bytes and latest output.
func installProgress(t *store.InstallTask) giode.Element {
	if !t.Running {
		if t.Err != nil {
			return giode.Text("Install failed: "+t.Err.Error(), giode.Styles{FontSize: theme.SizeXS, Color: theme.Danger})
		}
		return giode.Text(t.Step, giode.Styles{FontSize: theme.SizeXS, Color: theme.Success})
	}
	step := t.Step
	frac := 0.0
	if t.Total > 0 {
		frac = float64(t.Done) / float64(t.Total)
		step += fmt.Sprintf(" · %s of %s", mib(t.Done), mib(t.Total))
	} else if t.Done > 0 {
		step += " · " + mib(t.Done)
	}
	kids := []giode.Element{
		giode.Text(step, giode.Styles{FontSize: theme.SizeXS, Color: theme.Text}),
		components.ProgressBar(frac, 4),
	}
	if n := len(t.Lines); n > 0 {
		kids = append(kids, giode.Text(t.Lines[n-1], theme.Mono(11).With(giode.Styles{Color: theme.Muted, MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis})))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 6, Padding: giode.UniformInset(10), Background: theme.Sunken, BorderRadius: theme.RadiusMD}, kids...)
}

func mib(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
}
