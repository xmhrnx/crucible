package fields

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xmhrnx/giode"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

var modeNames = map[engine.Mode]string{
	engine.ModeSingle:   "Single",
	engine.ModeBatch:    "Batch",
	engine.ModeMultiRef: "Multi-ref",
}

// imageField takes input images: drop, paste, pick files or a folder, or
// reuse the last output. Its mode decides how they become jobs.
type imageField struct {
	c      Ctx
	modes  []engine.Mode
	mode   *giode.SegmentedElement
	add    *giode.ButtonElement
	folder *giode.ButtonElement
	paste  *components.IconAction
	last   *components.IconAction
	clear  *components.IconAction
	batch  *batchFolder
	// Per-image prompts for batch mode: the Prompts screen and a JSON file.
	prompts    *giode.ButtonElement
	importJSON *components.IconAction
	// thumbs shows every image of a long list, scrolling, building only
	// the rows in view.
	thumbs *components.LazyGrid
}

func newImageField(c Ctx) Field {
	f := &imageField{c: c}
	cap, _ := engine.Lookup(c.F.Manifest.Architecture)
	modes := c.In.Modes
	if len(modes) == 0 {
		modes = []engine.Mode{engine.ModeSingle}
	}
	for _, m := range modes {
		if cap.HasMode(m) {
			f.modes = append(f.modes, m)
		}
	}
	if len(f.modes) == 0 {
		f.modes = []engine.Mode{engine.ModeSingle}
	}
	if len(f.modes) > 1 {
		labels := make([]string, len(f.modes))
		for i, m := range f.modes {
			labels[i] = modeNames[m]
		}
		f.mode = giode.Input.Segmented(labels...).OnChange(func(i int) {
			v := f.value()
			v.Mode = f.modes[i]
			if v.Mode != engine.ModeBatch {
				v.Folder = ""
			}
			f.set(v)
		})
		f.mode.Styles(giode.Styles{Width: -1, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text, FontSize: theme.SizeSM})
		for i, m := range f.modes {
			if m == f.value().Mode {
				f.mode.SetSelected(i)
			}
		}
	}
	f.add = components.NewButton(components.ButtonSecondary, "Add images", "plus", func() {
		c.S.PickFiles(jobsImageTypes(), f.value().Mode != engine.ModeSingle, f.addPaths)
	})
	f.folder = components.NewButton(components.ButtonSecondary, "Folder", "folder-open", func() {
		c.S.PickFolder("Folder of input images", func(p string) {
			v := f.value()
			v.Mode, v.Folder = engine.ModeBatch, p
			if v.Glob == "" {
				v.Glob = "*"
			}
			f.set(v)
			f.syncMode()
		})
	})
	f.paste = components.NewIconAction("clipboard", "Paste image from clipboard", f.pasteImage)
	f.last = components.NewIconAction("rotate", "Use last output as input", func() {
		if c.S.LastOutput == "" {
			c.S.Toast(giode.ToastInfo, "No output yet")
			return
		}
		f.addPaths([]string{c.S.LastOutput})
	})
	f.clear = components.NewIconAction("trash", "Remove all images", func() {
		v := f.value()
		v.Paths, v.Folder = nil, ""
		f.set(v)
	})
	f.batch = newBatchFolder(f)
	f.thumbs = components.NewLazyGrid(func() int { return len(f.value().Paths) },
		func(i int) any { return f.value().Paths[i] },
		func(i int) giode.Element { return imageThumb(c.S, f.value().Paths[i], i, func() { f.remove(i) }) },
		84, thumbRowHeight, theme.Gap2)
	f.prompts = components.NewButton(components.ButtonSecondary, "Prompts per image", "pencil", func() {
		c.S.OpenPrompts(c.F, c.In.ID)
	})
	f.importJSON = components.NewIconAction("upload", "Import per-image prompts (JSON)", func() {
		c.S.ImportPrompts(c.F, c.In.ID)
	})
	return f
}

// thumbRowHeight is a row of imageThumb: the square and its file name.
const thumbRowHeight = 84 + 4 + 16

func jobsImageTypes() []string { return []string{"png", "jpg", "jpeg", "webp"} }

func (f *imageField) value() jobs.ImageValue {
	v, _ := f.c.F.Values[f.c.In.ID].(jobs.ImageValue)
	if v.Mode == "" {
		v.Mode = f.modes[0]
	}
	return v
}

func (f *imageField) set(v jobs.ImageValue) {
	f.c.F.Set(f.c.In.ID, v)
	f.c.S.Viewing = ""
}

func (f *imageField) syncMode() {
	if f.mode == nil {
		return
	}
	for i, m := range f.modes {
		if m == f.value().Mode {
			f.mode.SetSelected(i)
		}
	}
}

func (f *imageField) limit() int { return f.limitFor(f.value().Mode) }

func (f *imageField) limitFor(m engine.Mode) int {
	switch m {
	case engine.ModeSingle:
		return 1
	case engine.ModeMultiRef:
		return max(f.c.In.MaxRefs, 1)
	}
	return 1 << 20
}

// addPaths adds images, replacing in single mode and capping multi_ref.
func (f *imageField) addPaths(paths []string) {
	v := f.value()
	var ok []string
	for _, p := range paths {
		if strings.EqualFold(filepath.Ext(p), ".json") && f.has(engine.ModeBatch) {
			f.c.S.ImportPromptsFile(f.c.F, f.c.In.ID, p)
			return
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			v.Mode, v.Folder = engine.ModeBatch, p
			continue
		}
		if jobs.IsImage(p) {
			ok = append(ok, p)
		} else {
			f.c.S.Toast(giode.ToastWarning, "%s isn't a PNG, JPEG or WebP image", filepath.Base(p))
		}
	}
	if len(ok) > 1 && v.Mode == engine.ModeSingle {
		for _, m := range f.modes {
			if m == engine.ModeMultiRef || (m == engine.ModeBatch && f.value().Mode == engine.ModeSingle) {
				v.Mode = m
				break
			}
		}
	}
	if v.Mode == engine.ModeSingle {
		v.Paths = nil
	}
	v.Paths = append(v.Paths, ok...)
	if n := f.limitFor(v.Mode); len(v.Paths) > n {
		v.Paths = v.Paths[len(v.Paths)-n:]
	}
	f.set(v)
	f.syncMode()
}

func (f *imageField) pasteImage() {
	s := f.c.S
	go func() {
		img, err := s.App.ReadClipboardImage(context.Background())
		if err == nil && img == nil {
			err = fmt.Errorf("the clipboard has no image")
		}
		var path string
		if err == nil {
			path = filepath.Join(s.TempDir(), fmt.Sprintf("pasted-%d.png", time.Now().UnixNano()))
			var out *os.File
			if out, err = os.Create(path); err == nil {
				err = png.Encode(out, img)
				if cerr := out.Close(); err == nil {
					err = cerr
				}
			}
		}
		s.App.Post(func() {
			if err != nil {
				s.Error(err)
				return
			}
			f.addPaths([]string{path})
		})
	}()
}

func (f *imageField) remove(i int) {
	giode.AfterLayout(func() {
		v := f.value()
		if i < len(v.Paths) {
			v.Paths = append(append([]string{}, v.Paths[:i]...), v.Paths[i+1:]...)
			f.set(v)
		}
	})
}

func (f *imageField) View() giode.Element {
	v := f.value()
	kids := []giode.Element{}
	if f.mode != nil {
		kids = append(kids, f.mode)
	}
	hint := "PNG, JPEG or WebP · drop, paste or browse"
	switch v.Mode {
	case engine.ModeBatch:
		hint = "Drop many files or a folder; one job per image"
	case engine.ModeMultiRef:
		hint = fmt.Sprintf("Up to %d images, passed together to one job", f.limit())
	}
	content := func(over bool) giode.Element {
		if len(v.Paths) == 0 && v.Folder == "" {
			return dropSurface(over, "Drop images here", hint)
		}
		var thumbs []giode.Element
		if len(v.Paths) <= components.MaxVisibleImages {
			for i, p := range v.Paths {
				thumbs = append(thumbs, imageThumb(f.c.S, p, i, func() { f.remove(i) }))
			}
		}
		border := giode.Color("transparent")
		if over {
			border = theme.Primary
		}
		return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap2, BorderColor: border, BorderWidth: 1, BorderRadius: theme.RadiusLG},
			components.If(len(thumbs) > 0, func() giode.Element {
				return giode.Row(giode.Styles{Gap: theme.Gap2, Width: -1, Wrap: giode.WrapWrap}, thumbs...)
			}),
			components.If(len(v.Paths) > components.MaxVisibleImages, func() giode.Element {
				// Every image, scrolling: about three rows show at a time.
				return giode.Stack(giode.Styles{Width: -1, Gap: 4},
					giode.Box(giode.Styles{Width: -1, Height: 3*thumbRowHeight + 2*theme.Gap2 + 30}, f.thumbs.View()),
					giode.Text(fmt.Sprintf("%d images · scroll for the rest", len(v.Paths)), giode.Styles{FontSize: theme.SizeXS, Color: theme.Subtle}))
			}),
			components.If(v.Folder != "", func() giode.Element { return f.batch.View() }),
		)
	}
	kids = append(kids, dropZone(f.c.F.Path+"/"+f.c.In.ID, f.addPaths, content))
	actions := []giode.Element{f.add}
	if f.has(engine.ModeBatch) {
		actions = append(actions, f.folder)
	}
	actions = append(actions, components.Spacer(), f.paste.View(false), f.last.View(false))
	if len(v.Paths) > 0 || v.Folder != "" {
		actions = append(actions, f.clear.View(false))
	}
	kids = append(kids, giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1}, actions...))
	if f.has(engine.ModeBatch) && v.Mode == engine.ModeBatch {
		kids = append(kids, f.promptsRow(v))
	}
	return frame(f.c, giode.Stack(giode.Styles{Gap: theme.Gap2, Width: -1}, kids...))
}

// promptsRow opens the per-image prompts and says how many images have one.
func (f *imageField) promptsRow(v jobs.ImageValue) giode.Element {
	note := giode.Text("Same prompt for every image", theme.Caption())
	if own := ownPrompts(v); own > 0 {
		note = giode.Text(fmt.Sprintf("%d with their own prompt", own), theme.Caption())
		if jobs.FormPrompt(f.c.F.Manifest, f.c.F.Values) == "" {
			// Without the form's prompt, the rest have nothing to run with.
			msg := "the rest are skipped (no prompt)"
			if v.Folder == "" {
				if n := len(v.Paths) - own; n > 0 {
					msg = fmt.Sprintf("%d without one will be skipped", n)
				} else {
					msg = ""
				}
			}
			if msg != "" {
				note = giode.Text(fmt.Sprintf("%d with their own prompt · %s", own, msg), giode.Styles{FontSize: theme.SizeSM, Color: theme.Warning})
			}
		}
	}
	return giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
		f.prompts,
		giode.Box(giode.Styles{FlexGrow: 1}, note),
		f.importJSON.View(false))
}

// ownPrompts counts the batch images that have their own prompt, without
// listing the folder (this runs every frame): the batch's files, and
// prompts for files under its folder.
func ownPrompts(v jobs.ImageValue) int {
	listed := map[string]bool{}
	for _, p := range v.Paths {
		listed[p] = true
	}
	dir := ""
	if v.Folder != "" {
		dir = filepath.Clean(v.Folder) + string(filepath.Separator)
	}
	n := 0
	for p, o := range v.PerImage {
		if strings.TrimSpace(o.Prompt) != "" && (listed[p] || (dir != "" && strings.HasPrefix(p, dir))) {
			n++
		}
	}
	return n
}

func (f *imageField) has(m engine.Mode) bool {
	for _, x := range f.modes {
		if x == m {
			return true
		}
	}
	return false
}
