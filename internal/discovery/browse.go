//go:build !ios

package discovery

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/ipv4"
)

const serviceName = service + ".local."

// Browse sends a short burst of DNS-SD questions with the unicast reply
// bit. Ephemeral sockets work alongside system mDNS daemons and need no
// long-lived multicast lock on Android.
func Browse(ctx context.Context, found func(Server)) error {
	q := new(dns.Msg)
	q.SetQuestion(serviceName, dns.TypePTR)
	q.RecursionDesired = false
	q.Question[0].Qclass |= 1 << 15
	packet, err := q.Pack()
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	pc := ipv4.NewPacketConn(conn)
	target := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	ifaces, _ := net.Interfaces()
	buf := make([]byte, 4096)
	seen := make(map[string]bool)
	for attempt := 0; attempt < 3 && ctx.Err() == nil; attempt++ {
		sent := false
		for _, iface := range ifaces {
			if iface.Flags&(net.FlagUp|net.FlagMulticast|net.FlagLoopback) != net.FlagUp|net.FlagMulticast {
				continue
			}
			if pc.SetMulticastInterface(&iface) == nil {
				if _, err := conn.WriteToUDP(packet, target); err == nil {
					sent = true
				}
			}
		}
		// Android can restrict enumeration of network interfaces.
		if !sent {
			if _, err := conn.WriteToUDP(packet, target); err != nil {
				return err
			}
		}
		_ = conn.SetReadDeadline(time.Now().Add(900 * time.Millisecond))
		for ctx.Err() == nil && len(seen) < 32 {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
					break
				}
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			if from.Port != 5353 || !from.IP.IsPrivate() {
				continue
			}
			var reply dns.Msg
			if reply.Unpack(buf[:n]) != nil || !reply.Response || reply.Id != q.Id {
				continue
			}
			if s, ok := parse(&reply, from.IP); ok && !seen[s.URL] {
				seen[s.URL] = true
				found(s)
			}
		}
	}
	return nil
}

// Never follow hostnames or arbitrary addresses from a discovery reply.
// Require the matching service, transport and advertised sender address.
func parse(msg *dns.Msg, ip net.IP) (Server, bool) {
	var name, host, scheme string
	var port int
	for _, rr := range msg.Answer {
		if p, ok := rr.(*dns.PTR); ok && p.Hdr.Name == serviceName && p.Hdr.Ttl > 0 && strings.HasSuffix(p.Ptr, "."+serviceName) {
			name = p.Ptr
			break
		}
	}
	if name == "" {
		return Server{}, false
	}
	for _, rr := range msg.Extra {
		if rr.Header().Name != name || rr.Header().Ttl == 0 {
			continue
		}
		switch x := rr.(type) {
		case *dns.SRV:
			host = x.Target
			port = int(x.Port)
		case *dns.TXT:
			for _, s := range x.Txt {
				if v, ok := strings.CutPrefix(s, "scheme="); ok {
					scheme = v
				}
			}
		}
	}
	for _, rr := range msg.Extra {
		if a, ok := rr.(*dns.A); ok && a.Hdr.Name == host && a.A.Equal(ip) && a.Hdr.Ttl > 0 {
			return server(strings.TrimSuffix(name, "."+serviceName), ip, port, scheme)
		}
	}
	return Server{}, false
}
