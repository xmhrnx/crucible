// Package logs is the Logs screen: the worker's live log, copyable, with
// the last 500 lines kept for crash reports.
package logs

import (
	"github.com/xmhrnx/giode"

	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// logLine is one log line with its level in color.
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
	return giode.Row(giode.Styles{Width: -1, Gap: 10, Wrap: giode.WrapNoWrap, Align: giode.AlignStart},
		giode.Box(giode.Styles{Width: 56}, giode.Text(l.Level, theme.Mono(11).With(giode.Styles{Color: color}))),
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(l.Msg, theme.Mono(12))))
}
