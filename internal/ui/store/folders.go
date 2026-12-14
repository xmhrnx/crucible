package store

import (
	"context"
	"os"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/open"
)

// RevealLabel names the native file manager action.
func RevealLabel() string {
	switch giode.CurrentPlatform {
	case giode.PlatformWindows:
		return "Show in Explorer"
	case giode.PlatformMacOS:
		return "Reveal in Finder"
	}
	return "Show in file manager"
}

// Reveal selects a file in its parent folder.
func (s *Store) Reveal(path string) {
	go func() {
		if err := open.Reveal(context.Background(), s.App, path); err != nil {
			s.App.Post(func() { s.Error(err) })
		}
	}()
}

// OpenOrCreateFolder makes a configured folder available before its first use.
func (s *Store) OpenOrCreateFolder(dir string) {
	go func() {
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			err = open.Folder(context.Background(), s.App, dir)
		}
		if err != nil {
			s.App.Post(func() { s.Error(err) })
		}
	}()
}
