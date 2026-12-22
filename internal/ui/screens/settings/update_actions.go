package settings

import (
	"context"
	"errors"

	"crucible/internal/selfupdate"
)

func (u *updateSection) cancelRequest() {
	if u.cancel != nil {
		u.cancel()
	}
}

func (u *updateSection) checkRelease() {
	if u.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.status = "Checking for updates…"
	go func() {
		defer cancel()
		message, err := selfupdate.Updates.Check(ctx)
		u.s.App.Post(func() {
			u.cancel = nil
			u.status = message
			if errors.Is(err, context.Canceled) {
				u.status = "Update check canceled."
			}
		})
	}()
}
