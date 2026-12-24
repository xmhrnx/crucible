// Package selfupdate connects the app window and Settings to one release service.
package selfupdate

import (
	_ "embed"
	"strings"

	"github.com/xmhrnx/giode/autoupdate"
	controls "github.com/xmhrnx/giode/autoupdate/controls"
)

// The release workflow records the exact tag, including any fourth
// component. Local builds must never overwrite a developer's executable.
//
//go:embed release.txt
var tag string

// Updates checks for releases and asks before it downloads or installs one.
var Updates = controls.New(autoupdate.Config{
	Repo: "crucible", Name: "Crucible", Version: strings.TrimSpace(tag),
}, "Crucible")
