package run

import (
	"errors"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// engineControls loads the model before the first job (Load) and frees
// everything the engine holds when the work is done (Shut down), with a
// line saying where the model is.
type engineControls struct {
	s    *store.Store
	load *giode.ButtonElement
	stop *giode.ButtonElement
}

func newEngineControls(s *store.Store) *engineControls {
	c := &engineControls{s: s}
	c.load = components.NewButton(components.ButtonSecondary, "Load", "zap", func() {
		if f := s.ActiveForm(); f != nil {
			if err := preload(s, f); err != nil {
				s.Error(err)
			}
		}
	})
	c.stop = components.NewButton(components.ButtonGhost, "Shut down", "power", func() {
		if !s.Runner.ShutDown() {
			s.Toast(giode.ToastWarning, "Wait for the running job to finish (or cancel it), then shut down.")
			return
		}
		s.Toast(giode.ToastInfo, "Engine shut down: its memory is free. The next job starts it again.")
	})
	return c
}

// preload queues a warm-up of the form's model ahead of everything else.
func preload(s *store.Store, f *store.Form) error {
	e := s.FreshEntry(f.Path)
	if e == nil {
		return errors.New("the manifest is gone")
	}
	if issues := manifest.Validate(e.Doc, true); issues.HasErrors() {
		return errors.New("the manifest has errors; fix them in the editor first")
	}
	j, err := jobs.WarmupJob(e.Doc, f.Values.Clone())
	if err != nil {
		return err
	}
	if !s.Runner.Preload(j) {
		s.Toast(giode.ToastInfo, "%s is already loaded", e.Name())
	}
	return nil
}

// View lays the row out for the form shown.
func (c *engineControls) View(f *store.Form) giode.Element {
	r := c.s.Runner
	text, color := c.status(f)
	loading := c.warming(f.Path)
	c.load.Label(map[bool]string{true: "Loading…", false: "Load"}[loading])
	c.load.Disabled(loading || len(c.s.Missing(c.s.Entry(f.Path))) > 0 || (r.Loaded != nil && r.Loaded.ManifestPath == f.Path && r.Loaded.Warm))
	c.stop.Disabled(r.Busy() || (!r.Client.Alive() && r.Loaded == nil))
	return giode.Row(giode.Styles{Width: -1, Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
		giode.Box(giode.Styles{Width: 8, Height: 8, BorderRadius: 4, Background: color}),
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(text, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted, MaxLines: 1,
			TextOverflow: giode.TextOverflowEllipsis})),
		c.load, c.stop)
}

// status says where this form's model is: ready, loading, not loaded, or
// another model holding the memory.
func (c *engineControls) status(f *store.Form) (string, giode.Color) {
	r := c.s.Runner
	switch {
	case c.warming(f.Path):
		return "Loading…", theme.Warning
	case r.Loaded != nil && r.Loaded.ManifestPath == f.Path && r.Loaded.Warm:
		return "Ready", theme.Success
	case r.Loaded != nil && r.Loaded.ManifestPath == f.Path:
		return "Loaded (reads weights on first run)", theme.Info
	case r.Loaded != nil:
		return r.Loaded.Name + " in memory", theme.Subtle
	case r.Client.Alive():
		return "Not loaded", theme.Subtle
	}
	return "Engine off", theme.Subtle
}

// warming reports a warm-up for the manifest running or waiting.
func (c *engineControls) warming(path string) bool {
	r := c.s.Runner
	for _, j := range append([]*jobs.Job{r.Current}, r.Queue...) {
		if j != nil && j.Warmup && j.ManifestPath == path {
			return true
		}
	}
	return false
}
