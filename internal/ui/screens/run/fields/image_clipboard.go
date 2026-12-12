package fields

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"
)

func (f *imageField) pasteImage() {
	s := f.c.S
	go func() {
		img, err := s.App.ReadClipboardImage(context.Background())
		if err == nil && img == nil {
			err = errors.New("the clipboard has no image")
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
