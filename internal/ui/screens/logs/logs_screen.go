package logs

import (
	"fmt"
	"strings"

	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// Screen is the Logs screen.
type Screen struct {
	s      *store.Store
	level  *giode.SegmentedElement
	scroll *giode.ScrollElement
	copy   *giode.CopyButtonElement
	clear  *giode.ButtonElement
}

// New builds the screen.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s}
	sc.level = giode.Input.Segmented("All", "Warnings", "Errors")
	sc.level.Styles(giode.Styles{Width: 280, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
	sc.copy = giode.CopyButton(sc.text)
	sc.clear = components.NewButton(components.ButtonGhost, "Clear", "trash", s.Runner.Client.Logs.Clear)
	sc.scroll = giode.Scroll(sc.content, giode.Styles{ScrollBar: theme.ScrollBar()}).Anchor(giode.AnchorBottom)
	return sc
}

func (sc *Screen) lines() []worker.LogLine {
	all := sc.s.Runner.Client.Logs.Lines()
	min := sc.level.Selected()
	if min == 0 {
		return all
	}
	out := all[:0:0]
	for _, l := range all {
		if l.Level == "error" || (min == 1 && (l.Level == "warn" || l.Level == "warning" || l.Level == "stderr")) {
			out = append(out, l)
		}
	}
	return out
}

func (sc *Screen) text() string {
	var b strings.Builder
	for _, l := range sc.lines() {
		fmt.Fprintf(&b, "[%s] %s\n", l.Level, l.Msg)
	}
	return b.String()
}

func (sc *Screen) content() giode.Element {
	rows := []giode.Element{}
	for _, l := range sc.lines() {
		rows = append(rows, logLine(l))
	}
	if len(rows) == 0 {
		rows = append(rows, giode.Text("No log lines yet.", theme.Caption()))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 3, Padding: giode.UniformInset(14)}, rows...)
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	r := sc.s.Runner
	sub := fmt.Sprintf("Worker pid %d · last 500 lines kept", r.Client.Pid())
	if r.Client.Pid() == 0 {
		sub = "Worker not running · last 500 lines kept"
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("Logs", sub, sc.level, sc.clear, sc.copy),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1, Margin: giode.Inset{Right: 24, Bottom: 24, Left: 24}, Background: theme.Sunken,
			BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1}, sc.scroll))
}
