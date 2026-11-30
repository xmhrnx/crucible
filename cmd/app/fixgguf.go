package main

import (
	"fmt"
	"os"

	"crucible/internal/gguf"
)

// fixGGUF converts a ComfyUI-GGUF file so stable-diffusion.cpp loads it.
func fixGGUF(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: app fix-gguf <in.gguf> [out.gguf]")
		return 2
	}
	src := args[0]
	dst := gguf.FixedPath(src)
	if len(args) == 2 {
		dst = args[1]
	}
	last := -1
	err := gguf.Fix(src, dst, func(done, total int64) {
		if pct := int(done * 100 / max(total, 1)); pct/10 != last/10 {
			last = pct
			fmt.Fprintf(os.Stderr, "\r%3d%%", pct)
		}
	})
	fmt.Fprintln(os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fix-gguf:", err)
		return 1
	}
	fmt.Println(dst)
	return 0
}
