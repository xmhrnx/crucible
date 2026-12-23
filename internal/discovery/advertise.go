package discovery

import (
	"context"
	"net"
	"slices"
	"time"

	zeroconf "github.com/libp2p/zeroconf/v2"
)

// Advertise follows the web server lifetime. Re-register on address
// changes, including when the application started before Wi-Fi connected.
func Advertise(ctx context.Context, port int, https bool, lan func() []net.IP) {
	scheme := "http"
	if https {
		scheme = "https"
	}
	var running *zeroconf.Server
	var previous []string
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	defer func() {
		if running != nil {
			running.Shutdown()
		}
	}()
	for ctx.Err() == nil {
		var ips []string
		for _, ip := range lan() {
			ips = append(ips, ip.String())
		}
		if running == nil || !slices.Equal(ips, previous) {
			if running != nil {
				running.Shutdown()
				running = nil
			}
			if len(ips) > 0 {
				running, _ = publish(instance, port, scheme, ips)
			}
			previous = ips
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func publish(name string, port int, scheme string, ips []string) (*zeroconf.Server, error) {
	var selected []net.Interface
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && slices.Contains(ips, n.IP.String()) {
				selected = append(selected, iface)
				break
			}
		}
	}
	if len(selected) == 0 {
		return nil, net.ErrClosed
	}
	return zeroconf.RegisterProxy(name, service, "local", port, name, ips, []string{"scheme=" + scheme}, selected, zeroconf.TTL(60))
}
