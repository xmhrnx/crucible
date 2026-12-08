package editor

import (
	"path/filepath"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
)

// Screen is the manifest editor.
type Screen struct {
	s      *store.Store
	drafts map[string]*Draft
	tabs   *giode.SegmentedElement
	form   *formTab
	json   *jsonTab
	issues *issuesPanel
	save   *giode.ButtonElement
	revert *giode.ButtonElement
	more   *giode.MenuElement
	moreEl giode.Element
	create *giode.ButtonElement
	imp    *giode.ButtonElement
	cur    *Draft
}

// New builds the editor; onNew opens the new-manifest wizard.
func New(s *store.Store, onNew func()) *Screen {
	sc := &Screen{s: s, drafts: map[string]*Draft{}, form: newFormTab(s), json: newJSONTab(), issues: newIssuesPanel()}
	sc.tabs = giode.Input.Segmented("Form", "JSON").Icons(theme.Icon("sliders", 13, ""), theme.Icon("code", 13, ""))
	sc.tabs.Styles(giode.Styles{Width: 200, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
	sc.save = components.NewButton(components.ButtonPrimary, "Save", "save", sc.saveDraft)
	sc.revert = components.NewButton(components.ButtonGhost, "Revert", "rotate", func() {
		if e := s.Entry(sc.cur.Path); e != nil {
			sc.drafts[sc.cur.Path] = NewDraft(e.Doc)
		}
	})
	sc.more = giode.Menu().
		Item("Duplicate", func() {
			if e := s.Entry(sc.cur.Path); e != nil {
				p, err := library.Duplicate(e.Doc)
				if err != nil {
					s.Error(err)
					return
				}
				s.RefreshEntry(p)
				s.Select(p)
				s.Editing = p
			}
		}).
		Item("Export with relative paths…", sc.export).
		Item(store.RevealLabel(), func() { s.Error(store.Reveal(sc.cur.Path)) })
	sc.moreEl = sc.more.Trigger(components.NewIconAction("grip", "More", func() {}).View(false))
	sc.create = components.NewButton(components.ButtonPrimary, "New manifest", "file-plus", onNew)
	sc.imp = components.NewButton(components.ButtonSecondary, "Import…", "upload", s.PickManifests)
	return sc
}

func (sc *Screen) saveDraft() {
	d := sc.cur
	if d == nil {
		return
	}
	if err := d.Save(); err != nil {
		sc.s.Error(err)
		return
	}
	sc.s.RefreshEntry(d.Path)
	if d.Issues.HasErrors() {
		sc.s.Toast(giode.ToastWarning, "Saved, with errors to fix")
		return
	}
	sc.s.Toast(giode.ToastSuccess, "Saved")
}

func (sc *Screen) export() {
	e := sc.s.Entry(sc.cur.Path)
	if e == nil {
		return
	}
	sc.s.PickFolder("Export relative to which folder?", func(root string) {
		id := strings.TrimSuffix(filepath.Base(e.Doc.Path), ".json")
		dest := filepath.Join(root, id+".json")
		if err := library.Export(e.Doc, root, dest); err != nil {
			sc.s.Error(err)
			return
		}
		sc.s.Toast(giode.ToastSuccess, "Exported to %s", dest)
	})
}

// draft returns the draft for the manifest being edited, refreshing it
// from disk when it has no unsaved changes.
func (sc *Screen) draft() *Draft {
	path := sc.s.Editing
	if path == "" || sc.s.Entry(path) == nil {
		path = sc.s.Active
		sc.s.Editing = path
	}
	e := sc.s.Entry(path)
	if e == nil {
		return nil
	}
	d := sc.drafts[path]
	raw := string(e.Doc.Raw)
	// Reload only when the file changed elsewhere: right after a save the
	// library still holds the old text until its re-check lands.
	if d == nil || (!d.Dirty() && raw != d.Disk && raw != d.Saved) {
		d = NewDraft(e.Doc)
		sc.drafts[path] = d
	}
	switch {
	case d.Dirty():
		d.FileIssues = nil
	case raw == d.Saved:
		d.Disk = raw
		d.FileIssues = fileIssues(e.Issues)
	}
	return d
}

// fileIssues are the issues only the file check finds (missing files,
// header mismatches).
func fileIssues(all manifest.Issues) manifest.Issues {
	var out manifest.Issues
	for _, is := range all {
		if strings.HasSuffix(is.Path, "/path") {
			out = append(out, is)
		}
	}
	return out
}

// shortcuts registers Save while the editor is open.
func (sc *Screen) shortcuts() {
	giode.Shortcuts(giode.Shortcut("Mod+S", sc.saveDraft))
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	d := sc.draft()
	sc.cur = d
	if d == nil {
		return components.EmptyState("code", "No manifest to edit", "A manifest describes a model's files and the form to run it with.",
			giode.Row(giode.Styles{Gap: theme.Gap2}, sc.imp, sc.create))
	}
	sc.shortcuts()
	sc.save.Disabled(!d.Dirty())
	if d.Dirty() {
		sc.save.Styles(theme.PrimaryButton())
	} else {
		sc.save.Styles(theme.PrimaryButton().With(giode.Styles{Opacity: 0.4}))
	}
	sc.revert.Disabled(!d.Dirty())
	var body giode.Element
	if sc.tabs.Selected() == 1 {
		body = sc.json.View(d)
	} else {
		body = sc.form.View(d)
	}
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		editorHeader(d, sc.tabs, sc.revert, sc.save, sc.moreEl, sc.more),
		giode.Row(giode.Styles{Width: -1, FlexGrow: 1, Gap: theme.Gap4, Wrap: giode.WrapNoWrap, Padding: giode.Inset{Right: 24, Bottom: 20, Left: 24}},
			giode.Box(giode.Styles{FlexGrow: 1, Height: -1}, body),
			sc.issues.View(d)))
}
