// Package hwinfo describes the machine's graphics hardware and memory, for
// picking a manifest's variant and warning when a model won't fit.
package hwinfo

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"crucible/internal/procattr"
)

// Info is what the app knows about the machine.
type Info struct {
	// Accelerator is the manifest variant key: cuda, rocm, vulkan, metal
	// or cpu.
	Accelerator string
	// GPU names the graphics adapter, "" when unknown.
	GPU string
	// VRAM is the memory models can use on the GPU in bytes: the card's
	// memory, or on Apple silicon the GPU's share of unified memory. 0
	// when unknown.
	VRAM int64
	// RAM is the system memory in bytes.
	RAM int64
	// Unified is set when the GPU and CPU share memory (Apple silicon).
	Unified bool
}

const GB = 1 << 30

// Detect looks at the machine. It runs a few small programs (nvidia-smi,
// sysctl), so call it off the UI goroutine.
func Detect() Info {
	in := Info{RAM: systemRAM(), Accelerator: "cpu"}
	switch runtime.GOOS {
	case "darwin":
		in.Accelerator, in.Unified = "metal", true
		in.GPU = run("sysctl", "-n", "machdep.cpu.brand_string")
		in.VRAM = MetalBudget(in.RAM)
		return in
	}
	if name, vram := nvidia(); name != "" {
		in.Accelerator, in.GPU, in.VRAM = "cuda", name, vram
		return in
	}
	if name, vram := otherGPU(); name != "" {
		in.Accelerator, in.GPU, in.VRAM = "vulkan", name, vram
	}
	return in
}

// MetalBudget is Metal's recommended working set for a Mac with ram bytes:
// about two thirds of memory up to 36 GB, about four fifths above (a 48 GB
// M5 Pro reports 40.2 GB).
func MetalBudget(ram int64) int64 {
	if ram <= 36*GB {
		return ram * 2 / 3
	}
	return ram * 82 / 100
}

func nvidia() (string, int64) {
	out := run("nvidia-smi", "--query-gpu=name,memory.total", "--format=csv,noheader,nounits")
	line, _, _ := strings.Cut(out, "\n")
	name, mib, ok := strings.Cut(line, ",")
	if !ok {
		return "", 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(mib), 10, 64)
	return strings.TrimSpace(name), n << 20
}

func run(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	procattr.Hide(cmd)
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// The engine's own startup lines are more precise than detection:
// stable-diffusion.cpp's CUDA backend prints each card's memory and Metal
// its working set.
var (
	cudaLineRe  = regexp.MustCompile(`Device \d+: ([^,]+),.*VRAM: (\d+) MiB`)
	metalLineRe = regexp.MustCompile(`recommendedMaxWorkingSetSize\s*=\s*([\d.]+) MB`)
)

// FromLog refines in with a worker log line, reporting whether it did.
func (in *Info) FromLog(line string) bool {
	if m := cudaLineRe.FindStringSubmatch(line); m != nil {
		n, _ := strconv.ParseInt(m[2], 10, 64)
		in.GPU, in.VRAM, in.Accelerator = strings.TrimSpace(m[1]), n<<20, "cuda"
		return true
	}
	if m := metalLineRe.FindStringSubmatch(line); m != nil {
		f, _ := strconv.ParseFloat(m[1], 64)
		in.VRAM = int64(f * (1 << 20))
		return true
	}
	return false
}
