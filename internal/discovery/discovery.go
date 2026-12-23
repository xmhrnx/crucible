// Package discovery advertises LAN-enabled Crucible servers and browses
// only their DNS-SD service. A result is a suggestion, never a trust anchor.
package discovery

import (
	"crypto/rand"
	"net"
	"strconv"
	"strings"
)

const service = "_crucible._tcp"

// An ephemeral label avoids broadcasting usernames or device hostnames.
var instance = "Crucible-" + rand.Text()[:8]

type Server struct {
	Name string
	URL  string
}

func server(name string, ip net.IP, port int, scheme string) (Server, bool) {
	if strings.EqualFold(name, instance) || !strings.HasPrefix(name, "Crucible-") || len(name) > 63 || port < 1 || port > 65535 || (scheme != "http" && scheme != "https") || ip.To4() == nil || !ip.IsPrivate() {
		return Server{}, false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return Server{}, false
		}
	}
	return Server{Name: name, URL: scheme + "://" + net.JoinHostPort(ip.String(), strconv.Itoa(port))}, true
}
