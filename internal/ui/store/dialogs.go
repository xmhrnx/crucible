package store

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/xmhrnx/giode/v2/system/files"
)

// PickFiles shows the file picker and calls done on the UI goroutine
// with the chosen paths.
func (s *Store) PickFiles(types []string, multiple bool, done func(paths []string)) {
	go func() {
		picked, err := files.Pick(context.Background(), s.App, files.PickOptions{Types: types, Multiple: multiple})
		paths := make([]string, 0, len(picked))
		for _, f := range picked {
			path := f.Path
			if (s.Mobile || path == "") && err == nil {
				path, err = copyPicked(s.TempDir(), f.Name, f)
			}
			f.Close()
			if err == nil {
				paths = append(paths, path)
			}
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

// Mobile pickers grant a stream, often with no filesystem path. Keep the
// original filename for imports and isolate different picks with the same name.
func copyPicked(root, name string, src io.Reader) (string, error) {
	dir, err := os.MkdirTemp(root, "pick-")
	if err != nil {
		return "", err
	}
	name = filepath.Base(name)
	if !filepath.IsLocal(name) || name == "." {
		name = "input"
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		_, err = io.Copy(f, src)
		if e := f.Close(); err == nil {
			err = e
		}
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return path, nil
}
