package logs

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// lineHeight is a log row's height: one line of 12dp monospace.
const lineHeight = 18

// logLine is one log line with its level in color, on one line; Copy
// gives the full text of long ones.
func logLine(l worker.LogLine) giode.Element {
	color := giode.Color(theme.Muted)
	switch l.Level {
	case "error":
		color = theme.Danger
	case "warn", "warning", "stderr":
		color = theme.Warning
	case "info":
		color = theme.Info
	}
	return giode.Row(giode.Styles{Width: -1, Height: lineHeight, Gap: 10, Wrap: giode.WrapNoWrap, Align: giode.AlignCenter,
		Padding: giode.SymmetricInset(14, 0)},
		giode.Box(giode.Styles{Width: 56}, giode.Text(l.Level, theme.Mono(11).With(giode.Styles{Color: color, MaxLines: 1}))),
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(l.Msg, theme.Mono(12).With(giode.Styles{MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}))))
}
