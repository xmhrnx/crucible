package settings

import (
	"time"

	"crucible/internal/webui"
)

// Keep interface enumeration out of the render loop. A change of port or
// protocol or network scope invalidates the links immediately, even during a restart.
type webAddresses struct {
	port      int
	lan       bool
	https     bool
	err       error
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
	https := server.Fingerprint() != ""
	if a.port != port || a.lan != lan || a.https != https || !now.Before(a.refresh) {
		*a = webAddresses{port: port, lan: lan, https: https, refresh: now.Add(5 * time.Second)}
		a.links, a.localOnly, a.err = server.Addresses()
	}
	return a.links, a.localOnly
}
