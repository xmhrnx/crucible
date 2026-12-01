//go:build !linux && !darwin && !windows

package hwinfo

func systemRAM() int64          { return 0 }
func otherGPU() (string, int64) { return "", 0 }
