package hwinfo

import "strconv"

func systemRAM() int64 {
	n, _ := strconv.ParseInt(run("sysctl", "-n", "hw.memsize"), 10, 64)
	return n
}

func otherGPU() (string, int64) { return "", 0 }
