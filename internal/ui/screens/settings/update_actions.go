package settings

import (
	"context"
	"errors"
	"github.com/xmhrnx/giode/autoupdate"
	"path/filepath"
	"strings"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/open"

	"crucible/internal/appupdate"
	"crucible/internal/jobs"
	"crucible/internal/ui/store"
)

func downloadLabel(f appupdate.File) string {
	label := "Download update"
	switch ext := filepath.Ext(f.Name); ext {
	case ".deb", ".rpm":
		label = "Download " + strings.ToUpper(ext[1:])
	}
	return label + " · " + store.FormatBytes(f.Size)
}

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
	u.file = appupdate.File{}
	u.problem, u.path = "", ""
	u.offers = nil
	u.status = "Checking for updates…"
	go func() {
		defer cancel()
		release, err := appupdate.Check(ctx, jobs.AppVersion, giode.AppBuild)
		u.s.App.Post(func() {
			u.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				u.status = "Update check canceled."
			case err != nil:
				u.status, u.problem = "Could not check for updates.", err.Error()
			case release == nil:
				u.status = "Crucible is up to date."
			default:
				u.status = "Crucible " + release.Version + " is available."
				if !autoupdate.Managed() {
					u.offer(release.Files)
				}
			}
		})
	}()
}

func (u *updateSection) download(file appupdate.File) {
	if u.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.problem = ""
	u.file = file
	u.done = 0
	u.status = "Downloading " + file.Name
	go func() {
		defer cancel()
		path, err := file.Download(ctx, u.s.App, func(done int64) {
			u.s.App.Post(func() {
				u.done = done
				u.status = "Downloading " + store.FormatBytes(done) + " of " + store.FormatBytes(file.Size)
			})
		})
		u.s.App.Post(func() {
			u.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				u.status = "Download canceled."
			case err != nil:
				u.status, u.problem = "Download failed.", err.Error()
			default:
				u.path, u.offers = path, nil
				u.status = "Verified and saved to " + path
				if file.Portable() {
					u.status += ". Quit Crucible before replacing your old executable."
				}
				u.s.Toast(giode.ToastSuccess, "Crucible update downloaded")
			}
		})
	}()
}

func (u *updateSection) openInstaller() {
	file, path := u.file, u.path
	go func() {
		err := file.Verify(path)
		if err == nil {
			err = open.With(context.Background(), u.s.App, path)
		}
		if err != nil {
			u.s.App.Post(func() { u.s.Error(err) })
		}
	}()
}
