package hwinfo

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var globalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func systemRAM() int64 {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return int64(m.TotalPhys)
}

// displayClass is the registry class of display adapters; each adapter's
// key has its name and (unlike WMI's 32-bit AdapterRAM) its full memory.
const displayClass = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

func otherGPU() (string, int64) {
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, displayClass, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return "", 0
	}
	defer root.Close()
	names, _ := root.ReadSubKeyNames(-1)
	var best int64
	var gpu string
	for _, n := range names {
		k, err := registry.OpenKey(root, n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		desc, _, _ := k.GetStringValue("DriverDesc")
		mem, _, err := k.GetIntegerValue("HardwareInformation.qwMemorySize")
		k.Close()
		low := strings.ToLower(desc)
		if err != nil || (!strings.Contains(low, "radeon") && !strings.Contains(low, "amd") && !strings.Contains(low, "arc")) {
			continue
		}
		if int64(mem) > best {
			best, gpu = int64(mem), desc
		}
	}
	return gpu, best
}
