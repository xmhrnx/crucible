package webui

import (
	"errors"
	"net"
	"strconv"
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
// guess first: private IPv4 addresses of interfaces that are up.
func Addresses(port int) []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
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
			ip := ipn.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			out = append(out, "http://"+net.JoinHostPort(ip.String(), strconv.Itoa(port)))
		}
	}
	return out
}
