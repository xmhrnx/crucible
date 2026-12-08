package settings

import (
	"fmt"
	"slices"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// idleChoices are the idle unload times offered, in minutes (0: never).
var idleChoices = []int{0, 5, 15, 30, 60, 120}

var idleLabels = []string{"Never", "5 minutes", "15 minutes", "30 minutes", "1 hour", "2 hours"}

// newIdleSelect picks how long the engine may idle before its model is
// freed.
func newIdleSelect(s *store.Store) *giode.SelectElement {
	cfg := s.Settings
	choices, labels := idleChoices, idleLabels
	if !slices.Contains(choices, cfg.IdleUnloadMinutes) {
		// A time set in settings.json by hand shows as itself.
		choices = append(slices.Clone(choices), cfg.IdleUnloadMinutes)
		labels = append(slices.Clone(labels), fmt.Sprintf("%d minutes", cfg.IdleUnloadMinutes))
	}
	sel := giode.Input.Select(theme.Field().With(giode.Styles{Width: 160}), labels...).HoverColor(theme.Hover)
	sel.SetSelected(slices.Index(choices, cfg.IdleUnloadMinutes))
	sel.OnChange(func(i int) {
		if i < 0 || i >= len(choices) {
			return
		}
		cfg.IdleUnloadMinutes = choices[i]
		s.Runner.SetIdleUnload(time.Duration(cfg.IdleUnloadMinutes) * time.Minute)
		s.SaveSettings()
	})
	return sel
}
