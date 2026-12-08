package shell

import (
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// CrashBanner appears when the worker died: the last log lines and a
// one-click restart.
type CrashBanner struct {
	s       *store.Store
	restart *giode.ButtonElement
	logs    *giode.ButtonElement
}

// NewCrashBanner builds the banner.
func NewCrashBanner(s *store.Store) *CrashBanner {
	return &CrashBanner{s: s,
		restart: components.NewButton(components.ButtonDanger, "Restart worker", "refresh", s.Runner.RestartWorker),
		logs:    components.NewButton(components.ButtonSecondary, "Open logs", "terminal", func() { s.Go(store.ScreenLogs) }),
	}
}

// View lays the banner out, or nothing when the worker is fine.
func (c *CrashBanner) View() giode.Element {
	r := c.s.Runner
	if r.State != jobs.WorkerCrashed {
		return components.Hidden()
	}
	tail := r.Client.Causes()
	if len(tail) == 0 {
		for _, l := range r.Client.Logs.Tail(4) {
			tail = append(tail, l.Msg)
		}
	}
	if last := r.Client.LastLines(); len(last) > 0 {
		tail = append(append(tail, "last engine output:"), last...)
	}
	msg := r.CrashMsg + ". The app is fine; restart the worker to continue (the model will reload)."
	if h := worker.Hint(tail); h != "" {
		msg = r.CrashMsg + ". " + h + ". Restart the worker to continue."
	}
	return giode.Stack(giode.Styles{Width: -1, Padding: giode.Inset{Top: 12, Right: 16, Left: 16}},
		giode.Stack(giode.Styles{Width: -1, Gap: 8},
			components.Banner(components.BannerDanger, "The engine worker stopped",
				msg, c.logs, c.restart),
			components.If(len(tail) > 0, func() giode.Element {
				return giode.Box(giode.Styles{Width: -1, Padding: giode.SymmetricInset(12, 8), Background: theme.Sunken, BorderRadius: theme.RadiusMD},
					giode.Text(strings.Join(tail, "\n"), theme.Mono(11).With(giode.Styles{Color: theme.Muted})))
			}),
		),
	)
}
