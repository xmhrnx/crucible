package store

import (
	"context"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine/mlxenv"
	"crucible/internal/install"
)

// EngineCheck is a snapshot published on the UI thread. No network or
// filesystem access is needed when drawing the engine rows.
type EngineCheck struct {
	Checking bool
	Checked  time.Time
	Release  install.Update
	Previous string
	Err      error
}

// WatchEngines checks installed desktop engines at startup and once per
// day while the app stays open. Downloads always need a button press.
func (s *Store) WatchEngines(ctx context.Context) {
	s.CheckEngines()
	go func() {
		tick := time.NewTicker(24 * time.Hour)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				s.App.Post(s.CheckEngines)
			}
		}
	}()
}

func (s *Store) CheckEngines() {
	s.checkEngine(EngineSDCpp)
	s.checkEngine(EngineTorch)
	if mlxenv.Supported() {
		s.checkEngine(EngineMLX)
	}
}

func (s *Store) checkEngine(engine string) {
	if s.Installing(engine) {
		return
	}
	if s.EngineChecks == nil {
		s.EngineChecks = map[string]*EngineCheck{}
	}
	old := s.EngineChecks[engine]
	if old != nil && old.Checking {
		return
	}
	c := &EngineCheck{Checking: true}
	if old != nil {
		c.Release, c.Previous = old.Release, old.Previous
	}
	s.EngineChecks[engine] = c
	go func() {
		u, err := install.CheckUpdate(context.Background(), engine)
		prev := install.PreviousVersion(engine)
		s.App.Post(func() {
			if s.EngineChecks[engine] != c {
				return
			}
			notify := u.Version != "" && u.Version != c.Release.Version
			*c = EngineCheck{Checked: time.Now(), Release: u, Previous: prev, Err: err}
			if notify {
				s.Toast(giode.ToastInfo, "%s update available in Settings → Engines", EngineName(engine))
			}
		})
	}()
}

func (s *Store) UpdateEngine(engine string) {
	c := s.EngineChecks[engine]
	if c == nil || c.Checking || c.Release.Version == "" {
		return
	}
	s.installEngine(engine, c.Release.Apply)
}

func (s *Store) RollbackEngine(engine string) {
	s.installEngine(engine, func(ctx context.Context, p *install.Progress) error {
		return install.Rollback(ctx, engine, p)
	})
}
