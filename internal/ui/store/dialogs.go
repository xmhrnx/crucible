package store

import (
	"context"

	"github.com/xmhrnx/giode/v2/system/files"
)

// PickFiles shows the file picker and calls done on the UI goroutine
// with the chosen paths.
func (s *Store) PickFiles(types []string, multiple bool, done func(paths []string)) {
	go func() {
		picked, err := files.Pick(context.Background(), s.App, files.PickOptions{Types: types, Multiple: multiple})
		paths := make([]string, 0, len(picked))
		for _, f := range picked {
			paths = append(paths, f.Path)
			f.Close()
		}
		s.App.Post(func() {
			if err != nil {
				s.Error(err)
				return
			}
			done(paths)
		})
	}()
}

// PickFolder shows the folder picker.
func (s *Store) PickFolder(title string, done func(path string)) {
	go func() {
		p, err := files.PickFolder(context.Background(), s.App, files.FolderOptions{Title: title})
		s.App.Post(func() {
			if err != nil {
				s.Error(err)
				return
			}
			done(p)
		})
	}()
}

// ImageTypes are the picker filters for image inputs.
var ImageTypes = []string{"png", "jpg", "jpeg", "webp"}

// ModelTypes are the picker filters for model files.
var ModelTypes = []string{"gguf", "safetensors", "ckpt", "sft"}
