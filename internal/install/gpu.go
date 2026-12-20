package install

import (
	"context"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// nvidiaDriver returns the NVIDIA driver's major version, or 0 without an
// NVIDIA GPU.
func nvidiaDriver() int {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := output(ctx, "nvidia-smi", "--query-gpu=driver_version", "--format=csv,noheader")
	if err != nil {
		return 0
	}
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	major, _, _ := strings.Cut(first, ".")
	n, _ := strconv.Atoi(strings.TrimSpace(major))
	return n
}

// windowsGPUs lists the graphics adapters' names.
func windowsGPUs() string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, _ := output(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-CimInstance Win32_VideoController).Name -join '; '")
	return out
}

var amdOrArc = regexp.MustCompile(`Radeon|AMD|\bArc\b`)

// linuxVulkan reports a Vulkan loader on a Linux system.
func linuxVulkan() bool {
	for _, d := range []string{"/usr/lib/x86_64-linux-gnu", "/usr/lib/aarch64-linux-gnu", "/usr/lib64", "/usr/lib", "/lib/x86_64-linux-gnu"} {
		if _, err := os.Stat(d + "/libvulkan.so.1"); err == nil {
			return true
		}
	}
	return false
}

// glibcVersion is the C library's version on Linux, e.g. "2.39".
func glibcVersion() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	out, err := output(context.Background(), "getconf", "GNU_LIBC_VERSION")
	if err != nil {
		return ""
	}
	f := strings.Fields(out)
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// versionLess compares dotted versions numerically.
func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}
