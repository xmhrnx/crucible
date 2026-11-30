package components

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
)

// ArchBadge shows an architecture key in its family color.
func ArchBadge(arch string) giode.Element {
	if arch == "" {
		return Badge("broken", theme.Danger)
	}
	return Badge(arch, theme.ArchColor(arch))
}
