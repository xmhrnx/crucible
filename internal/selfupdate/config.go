// Package selfupdate connects published builds to their GitHub releases.
package selfupdate

import (
	_ "embed"
	"strings"

	"github.com/xmhrnx/giode/autoupdate"
	"github.com/xmhrnx/giode/v2/system/notification"
)

// The release workflow records the exact tag, including any fourth
// component. Local builds must never overwrite a developer's executable.
//
//go:embed release.txt
var tag string

func Config() autoupdate.Config {
	return autoupdate.Config{
		Repo: "crucible", Name: "Crucible", Version: strings.TrimSpace(tag),
		Notify: func(message string) {
			_, _ = notification.Show(notification.Notification{ID: "app-update", Title: "Crucible", Body: message})
		},
	}
}

// Updates handles both scheduled checks and user requests in this process.
var Updates = Config().NewService()
