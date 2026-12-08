package fields

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/theme"
)

type unknownField struct{ c Ctx }

func (u unknownField) View() giode.Element {
	return frame(u.c, giode.Text("Unsupported input type "+u.c.In.Type, giode.Styles{FontSize: theme.SizeSM, Color: theme.Danger}))
}
