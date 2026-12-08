package run

import (
	"fmt"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/download"
	"crucible/internal/library"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// downloadCard offers a manifest's missing files for download and shows
// their progress.
type downloadCard struct {
	s     *store.Store
	start *giode.ButtonElement
	open  *giode.ButtonElement
	entry *library.Entry
}

func newDownloadCard(s *store.Store) *downloadCard {
	c := &downloadCard{s: s}
	c.start = components.NewButton(components.ButtonPrimary, "Download", "download", func() { s.DownloadMissing(c.entry) })
	c.open = components.NewButton(components.ButtonGhost, "Downloads", "external", func() { s.Go(store.ScreenDownloads) })
	return c
}

// View lays the card out, or nothing when every file is here.
func (c *downloadCard) View(e *library.Entry) giode.Element {
	c.entry = e
	items := c.s.Missing(e)
	if len(items) == 0 {
		return components.Hidden()
	}
	var size, done, total int64
	var speed float64
	active, failed := 0, 0
	var firstErr error
	for _, it := range items {
		size += it.Size
		t := c.s.Downloads.Find(it.Dest)
		if t == nil {
			continue
		}
		done += t.Done
		total += t.Total
		speed += t.Speed
		switch {
		case t.Active():
			active++
		case t.State == download.Failed:
			failed++
			if firstErr == nil {
				firstErr = t.Err
			}
		}
	}
	title := fmt.Sprintf("%d model file%s to download", len(items), plural(len(items)))
	if size > 0 {
		title += " · " + store.FormatBytes(size)
	}
	if active == 0 {
		body := "The manifest says where to get them; they're saved to the models folder (Settings → Downloads)."
		if firstErr != nil {
			body = firstErr.Error()
		}
		c.start.Label(map[bool]string{true: "Retry", false: "Download"}[failed > 0])
		kind := components.BannerInfo
		if failed > 0 {
			kind = components.BannerDanger
		}
		return components.Banner(kind, title, body, c.start)
	}
	frac := 0.0
	if total > 0 {
		frac = float64(done) / float64(total)
	}
	line := fmt.Sprintf("%s of %s", store.FormatBytes(done), store.FormatBytes(total))
	if speed > 0 && total > done {
		line += fmt.Sprintf(" · %s/s · %s left", store.FormatBytes(int64(speed)),
			store.FormatDuration(secondsDur(float64(total-done)/speed)))
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 8, Padding: giode.UniformInset(12), Background: theme.Raised,
		BorderRadius: theme.RadiusLG, BorderColor: theme.Border, BorderWidth: 1},
		giode.Row(giode.Styles{Width: -1, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(fmt.Sprintf("Downloading %d file%s · %s", len(items), plural(len(items)), store.FormatBytes(total)), giode.Styles{FontSize: theme.SizeSM, FontWeight: giode.FontWeightMedium, Color: theme.Text})),
			c.open),
		components.ProgressBar(frac, 6),
		giode.Text(line, giode.Styles{FontSize: theme.SizeXS, Color: theme.Muted}))
}
