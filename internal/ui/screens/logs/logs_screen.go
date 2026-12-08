package logs

import (
	"fmt"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// Screen is the Logs screen. Only the rows in view are built, and the
// filtered lines are recomputed only when the log or the filter changes.
type Screen struct {
	s     *store.Store
	level *giode.SegmentedElement
	list  *giode.VirtualListElement
	copy  *giode.CopyButtonElement
	clear *giode.ButtonElement

	shown   []worker.LogLine
	version uint64
	filter  int
}

// New builds the screen.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s}
	sc.level = giode.Input.Segmented("All", "Warnings", "Errors")
	sc.level.Styles(giode.Styles{Width: 280, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
	sc.copy = giode.CopyButton(sc.text)
	sc.clear = components.NewButton(components.ButtonGhost, "Clear", "trash", s.Runner.Client.Logs.Clear)
	sc.list = giode.VirtualList(func() int { return len(sc.shown) }, lineHeight,
		func(i int) giode.Element { return logLine(sc.shown[i]) }, giode.Styles{}).Overscan(10)
	sc.version = ^uint64(0)
	return sc
}

// refresh refilters the log when it or the filter changed, and keeps the
// newest line in view when the list was showing the end.
func (sc *Screen) refresh() {
	logs := sc.s.Runner.Client.Logs
	v, level := logs.Version(), sc.level.Selected()
	if v == sc.version && level == sc.filter {
		return
	}
	_, last := sc.list.VisibleRange()
	following := last >= len(sc.shown)-2 || sc.version == ^uint64(0)
	sc.version, sc.filter = v, level
	sc.shown = filterLevel(logs.Lines(), level)
	if following && len(sc.shown) > 0 {
		sc.list.ScrollToIndex(len(sc.shown)-1, giode.ScrollAlignEnd)
	}
}

// filterLevel keeps all lines (0), warnings and errors (1) or errors (2).
func filterLevel(all []worker.LogLine, level int) []worker.LogLine {
	if level == 0 {
		return all
	}
	out := all[:0:0]
	for _, l := range all {
		if l.Level == "error" || (level == 1 && (l.Level == "warn" || l.Level == "warning" || l.Level == "stderr")) {
			out = append(out, l)
		}
	}
	return out
}

func (sc *Screen) lines() []worker.LogLine {
	return filterLevel(sc.s.Runner.Client.Logs.Lines(), sc.level.Selected())
}

func (sc *Screen) text() string {
	var b strings.Builder
	for _, l := range sc.lines() {
		fmt.Fprintf(&b, "[%s] %s\n", l.Level, l.Msg)
	}
	return b.String()
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	sc.refresh()
	r := sc.s.Runner
	sub := fmt.Sprintf("Worker pid %d · last 5000 lines kept · Copy for full lines", r.Client.Pid())
	if r.Client.Pid() == 0 {
		sub = "Worker not running · last 5000 lines kept · Copy for full lines"
	}
	var body giode.Element = sc.list
	if len(sc.shown) == 0 {
		body = giode.Box(giode.Styles{Padding: giode.UniformInset(14)}, giode.Text("No log lines yet.", theme.Caption()))
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("Logs", sub, sc.level, sc.clear, sc.copy),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1, Margin: giode.Inset{Right: 24, Bottom: 24, Left: 24}, Background: theme.Sunken,
			BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1, Padding: giode.SymmetricInset(0, 8)}, body))
}
