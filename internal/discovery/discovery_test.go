//go:build !ios

package discovery

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestDiscovery(t *testing.T) {
	const name = "Crucible-Test." + serviceName
	ip := net.ParseIP("192.168.2.5")
	h := dns.RR_Header{Name: name, Ttl: 60}
	m := &dns.Msg{
		Answer: []dns.RR{&dns.PTR{Hdr: dns.RR_Header{Name: serviceName, Ttl: 60}, Ptr: name}},
		Extra: []dns.RR{
			&dns.SRV{Hdr: h, Port: 8443, Target: "host.local."},
			&dns.TXT{Hdr: h, Txt: []string{"scheme=https"}},
			&dns.A{Hdr: dns.RR_Header{Name: "host.local.", Ttl: 60}, A: ip},
		}}
	got, ok := parse(m, ip)
	if !ok || got.URL != "https://192.168.2.5:8443" {
		t.Fatal(got)
	}
	if _, ok := parse(m, net.ParseIP("192.168.2.6")); ok {
		t.Fatal("accepted unrelated sender")
	}
	m.Extra[1].(*dns.TXT).Txt = []string{"scheme=file"}
	if _, ok := parse(m, ip); ok {
		t.Fatal("unsafe scheme")
	}
	if _, ok := server(instance, ip, 7880, "http"); ok {
		t.Fatal("listed ourselves")
	}
	if _, ok := server("Crucible-test", net.ParseIP("1.2.3.4"), 7880, "http"); ok {
		t.Fatal("public IP")
	}
}

// Opt in because CI hosts may have no multicast-capable interface.
func TestMulticastLoopback(t *testing.T) {
	if os.Getenv("CRUCIBLE_TEST_MDNS") == "" {
		t.Skip("set CRUCIBLE_TEST_MDNS for multicast test")
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var ips []string
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			ips = append(ips, n.IP.String())
		}
	}
	host, err := publish("Crucible-UnitTest", 12345, "https", ips)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Shutdown()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var seen bool
	err = Browse(ctx, func(s Server) {
		if s.Name == "Crucible-UnitTest" {
			seen = true
			cancel()
		}
	})
	if err != nil || !seen {
		t.Fatalf("discovery failed, seen %v, err %v", seen, err)
	}
}
