package store

import (
	"context"

	"github.com/xmhrnx/giode"
)

// PickFiles shows the file picker and calls done on the UI goroutine
// with the chosen paths.
func (s *Store) PickFiles(types []string, multiple bool, done func(paths []string)) {
	go func() {
		files, err := s.App.PickFiles(context.Background(), giode.PickOptions{Types: types, Multiple: multiple})
		paths := make([]string, 0, len(files))
		for _, f := range files {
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
		p, err := s.App.PickFolder(context.Background(), giode.FolderOptions{Title: title})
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
