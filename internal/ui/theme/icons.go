package theme

import (
	"embed"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/styles/properties"
)

//go:embed icons
var iconFS embed.FS

// RegisterIcons makes every file in icons/ available by name to giode.Icon.
func RegisterIcons() error { return giode.RegisterIconsFS(iconFS, "icons") }

// Icon draws a named icon at size dp in a color ("" inherits).
func Icon(name string, size int, color giode.Color) giode.Element {
	return giode.Icon(name, giode.Styles{Width: properties.Width(size), Height: properties.Height(size), Color: color})
}
