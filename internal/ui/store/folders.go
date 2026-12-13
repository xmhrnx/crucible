package store

import (
	"context"
	"os"
	"path/filepath"

	"github.com/xmhrnx/giode/v2/system/open"
)

// OpenContainingFolderLabel names the file action shared by menus and tooltips.
const OpenContainingFolderLabel = "Open containing folder"

// OpenContainingFolder opens an existing file's parent in the file manager.
func (s *Store) OpenContainingFolder(path string) {
	s.openFolder(filepath.Dir(path), false)
}

// OpenOrCreateFolder makes a configured folder available before its first use.
func (s *Store) OpenOrCreateFolder(dir string) {
	s.openFolder(dir, true)
}

func (s *Store) openFolder(dir string, create bool) {
	go func() {
		var err error
		if create {
			err = os.MkdirAll(dir, 0o755)
		}
		if err == nil {
			err = open.Folder(context.Background(), s.App, dir)
		}
		if err != nil {
			s.App.Post(func() { s.Error(err) })
		}
	}()
}
