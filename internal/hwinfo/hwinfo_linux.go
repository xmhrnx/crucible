package hwinfo

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func systemRAM() int64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			return kb << 10
		}
	}
	return 0
}

// otherGPU finds an AMD or Intel card through sysfs: amdgpu reports its
// memory, Intel's xe driver per tile.
func otherGPU() (string, int64) {
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*/device")
	var name string
	var best int64
	for _, dev := range cards {
		vendor := readTrim(filepath.Join(dev, "vendor"))
		if vendor != "0x1002" && vendor != "0x8086" {
			continue
		}
		n := readInt(filepath.Join(dev, "mem_info_vram_total"))
		if n == 0 {
			matches, _ := filepath.Glob(filepath.Join(dev, "tile*", "vram*", "size"))
			for _, m := range matches {
				n += readInt(m)
			}
		}
		if n > best || name == "" {
			best = n
			name = map[string]string{"0x1002": "AMD GPU", "0x8086": "Intel GPU"}[vendor]
			if p := readTrim(filepath.Join(dev, "product_name")); p != "" {
				name = p
			}
		}
	}
	if best == 0 && name == "Intel GPU" {
		return "", 0 // integrated graphics
	}
	return name, best
}

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readInt(p string) int64 {
	n, _ := strconv.ParseInt(readTrim(p), 0, 64)
	return n
}
