package fields

import (
	"fmt"

	"github.com/xmhrnx/giode"

	"crucible/internal/jobs"
	"crucible/internal/ui/theme"
)

// batchFolder shows the batch folder with its glob, the recursive switch
// and how many images match.
type batchFolder struct {
	f         *imageField
	glob      *giode.InputElement
	recursive *giode.SwitchElement

	countKey string
	count    int
	err      error
}

func newBatchFolder(f *imageField) *batchFolder {
	b := &batchFolder{f: f}
	v := f.value()
	b.glob = giode.Input.Text("*", theme.Field().With(giode.Styles{Width: 110, FontSize: theme.SizeSM})).OnChange(func(s string) {
		v := f.value()
		v.Glob = s
		f.set(v)
	})
	b.glob.SetText(v.Glob)
	b.recursive = giode.Input.Switch("Subfolders", giode.Styles{Color: theme.Muted, FontSize: theme.SizeSM}).OnChange(func(on bool) {
		v := f.value()
		v.Recursive = on
		f.set(v)
	})
	b.recursive.SetChecked(v.Recursive)
	return b
}

func (b *batchFolder) View() giode.Element {
	v := b.f.value()
	if key := fmt.Sprint(v.Folder, v.Glob, v.Recursive); key != b.countKey {
		files, err := jobs.ExpandImages(jobs.ImageValue{Folder: v.Folder, Glob: v.Glob, Recursive: v.Recursive})
		b.countKey, b.count, b.err = key, len(files), err
	}
	count := fmt.Sprintf("%d images → %d jobs", b.count, b.count)
	color := giode.Color(theme.Success)
	if b.err != nil {
		count, color = b.err.Error(), theme.Danger
	} else if b.count == 0 {
		color = theme.Warning
	}
	return giode.Stack(giode.Styles{Width: -1, Gap: 8, Padding: giode.UniformInset(10), Background: theme.Sunken, BorderRadius: theme.RadiusMD},
		giode.Row(giode.Styles{Gap: 8, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
			theme.Icon("folder", 15, theme.Primary),
			giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(v.Folder, theme.Mono(11).With(giode.Styles{MaxLines: 1, TextOverflow: giode.TextOverflowEllipsis}))),
		),
		giode.Row(giode.Styles{Gap: 10, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
			b.glob, giode.Box(giode.Styles{FlexGrow: 1}, b.recursive)),
		giode.Text(count, giode.Styles{FontSize: theme.SizeXS, Color: color}),
	)
}
