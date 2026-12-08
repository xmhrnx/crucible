package webui

import (
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// isAddrInUse reports whether a listen error means the port is taken.
func isAddrInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	// Windows reports WSAEADDRINUSE (10048) through os.SyscallError.
	var se interface{ Unwrap() error }
	if errors.As(err, &se) {
		var errno syscall.Errno
		if errors.As(se.Unwrap(), &errno) && errno == 10048 {
			return true
		}
	}
	return false
}

// Addresses are the URLs other devices on the network can open, best
// guess first: private IPv4 addresses of interfaces that are up, without
// the virtual adapters of WSL, Hyper-V, Docker and virtual machines,
// home-network ranges (192.168.x.x) before 10.x.x.x before 172.16-31.x.x,
// which is where virtual adapters usually sit.
func Addresses(port int) []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var ips []net.IP
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || isVirtual(ifc.Name) {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if ip := ipn.IP.To4(); ip != nil && ip.IsPrivate() {
				ips = append(ips, ip)
			}
		}
	}
	slices.SortStableFunc(ips, func(a, b net.IP) int { return rank(a) - rank(b) })
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, "http://"+net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	}
	return out
}

// virtualNames are parts of the names of adapters other devices can't
// reach: WSL and Hyper-V (vEthernet), Docker, VirtualBox, VMware, libvirt.
var virtualNames = []string{"vethernet", "wsl", "hyper-v", "docker", "br-", "veth", "virbr", "virtualbox", "vboxnet", "vmware", "vmnet", "zt", "tailscale", "utun"}

// isVirtual reports whether an adapter's name marks it as virtual.
func isVirtual(name string) bool {
	n := strings.ToLower(name)
	for _, v := range virtualNames {
		if strings.HasPrefix(n, v) || (len(v) > 3 && strings.Contains(n, v)) {
			return true
		}
	}
	return false
}

// rank orders private ranges by how likely they are a home or office LAN.
func rank(ip net.IP) int {
	switch ip[0] {
	case 192:
		return 0
	case 10:
		return 1
	default:
		return 2
	}
}
