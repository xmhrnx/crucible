package store

import (
	"context"

	"github.com/xmhrnx/giode/v2/system/share"
)

// ShareOutput opens the device share sheet so the user can save or send a result.
func (s *Store) ShareOutput(path string) {
	go func() {
		if err := share.Share(context.Background(), s.App, share.File{Path: path}); err != nil {
			s.App.Post(func() { s.Error(err) })
		}
	}()
}
