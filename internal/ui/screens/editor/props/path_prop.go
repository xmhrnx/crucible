package props

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

type pathProp struct {
	last   string
	input  *giode.InputElement
	browse *components.IconAction
	set    func(string)
}

// Path edits a file path with a Browse button; picked files are written
// relative to the manifest's folder when they're inside it.
func Path(s *store.Store, key, label, base string, issues manifest.Issues, get func() string, set func(string)) giode.Element {
	return pathField(s, key, label, base, false, issues, get, set)
}

// Folder is Path for a folder: Browse picks a folder.
func Folder(s *store.Store, key, label, base string, issues manifest.Issues, get func() string, set func(string)) giode.Element {
	return pathField(s, key, label, base, true, issues, get, set)
}

func pathField(s *store.Store, key, label, base string, folder bool, issues manifest.Issues, get func() string, set func(string)) giode.Element {
	scope := "prop-path"
	if folder {
		scope = "prop-folder"
	}
	p := giode.Keyed(scope, key, func() *pathProp {
		p := &pathProp{}
		p.input = giode.Input.Text("./models/…", theme.Field().With(theme.Mono(12))).OnChange(func(v string) {
			if v != p.last {
				p.last = v
				p.set(v)
			}
		})
		p.last = get()
		p.input.SetText(p.last)
		picked := func(path string) {
			if path == "" {
				return
			}
			v := manifest.Relativize(base, path)
			p.last = v
			p.input.SetText(v)
			p.set(v)
		}
		if folder {
			p.browse = components.NewIconAction("folder-open", "Choose folder", func() {
				s.PickFolder(label, picked)
			})
		} else {
			p.browse = components.NewIconAction("folder-open", "Choose file", func() {
				s.PickFiles(store.ModelTypes, false, func(paths []string) {
					if len(paths) > 0 {
						picked(paths[0])
					}
				})
			})
		}
		return p
	})
	p.set = set
	return components.FieldRow(label, "", nil,
		giode.Row(giode.Styles{Width: -1, Gap: 6, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap},
			giode.Box(giode.Styles{FlexGrow: 1}, p.input), p.browse.View(false)),
		issues)
}
