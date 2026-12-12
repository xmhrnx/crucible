package settings

import (
	"fmt"
	"time"

	"crucible/internal/webui"
)

// Keep interface enumeration out of the render loop. A change of port or
// network scope invalidates the links immediately, even during a restart.
type webAddresses struct {
	port      int
	lan       bool
	refresh   time.Time
	links     []string
	localOnly bool
}

func (a *webAddresses) urls(server *webui.Server, now time.Time) ([]string, bool) {
	if server == nil || !server.Running() {
		*a = webAddresses{}
		return nil, true
	}
	port, lan := server.Port(), server.LAN()
	if port == 0 {
		return nil, true
	}
	if a.port != port || a.lan != lan || !now.Before(a.refresh) {
		*a = webAddresses{port: port, lan: lan, refresh: now.Add(5 * time.Second)}
		if lan {
			a.links = webui.Addresses(port)
		}
		if len(a.links) == 0 {
			a.localOnly = true
			a.links = []string{fmt.Sprintf("http://127.0.0.1:%d", port)}
		}
	}
	return a.links, a.localOnly
}
