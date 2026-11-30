package fields

import (
	"image"
	"os"

	"github.com/xmhrnx/giode"

	"crucible/internal/ui/components"
	"crucible/internal/ui/theme"
)

// maskField summarizes the inpainting mask and opens the painter on the
// stage; it can also import a mask PNG.
type maskField struct {
	c     Ctx
	paint *giode.ButtonElement
	load  *components.IconAction
	clear *components.IconAction
}

func newMaskField(c Ctx) Field {
	f := &maskField{c: c}
	f.paint = components.NewButton(components.ButtonSecondary, "Paint mask", "brush", func() {
		c.S.Painting = !c.S.Painting
		c.S.Viewing = ""
	})
	f.load = components.NewIconAction("upload", "Import a mask PNG", func() {
		c.S.PickFiles([]string{"png"}, false, func(paths []string) {
			if len(paths) == 0 {
				return
			}
			img, err := decodeFile(paths[0])
			if err != nil {
				c.S.Error(err)
				return
			}
			c.F.Mask(c.In.For).Imported = img
		})
	})
	f.clear = components.NewIconAction("trash", "Clear the mask", func() { c.F.Mask(c.In.For).Clear() })
	return f
}

func decodeFile(path string) (image.Image, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	img, _, err := image.Decode(fh)
	return img, err
}

func (f *maskField) View() giode.Element {
	m := f.c.F.Mask(f.c.In.For)
	status, color := "No mask · the whole image is edited", giode.Color(theme.Muted)
	if !m.Empty() {
		status, color = strokes(len(m.Strokes)), theme.Success
		if m.Imported != nil {
			status = "Imported mask · " + status
		}
	}
	if f.c.S.Painting {
		f.paint.Label("Done painting")
	} else {
		f.paint.Label("Paint mask")
	}
	return frame(f.c, giode.Row(giode.Styles{Gap: theme.Gap2, Align: giode.AlignCenter, Wrap: giode.WrapNoWrap, Width: -1},
		f.paint,
		giode.Box(giode.Styles{FlexGrow: 1}, giode.Text(status, giode.Styles{FontSize: theme.SizeSM, Color: color})),
		f.load.View(false), f.clear.View(false)))
}

func strokes(n int) string {
	if n == 1 {
		return "1 stroke"
	}
	return itoa(n) + " strokes"
}
