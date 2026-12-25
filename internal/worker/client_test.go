package worker

import (
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// A line longer than the scanner's buffer must not leave the worker
// blocked on a full pipe.
func TestLongOutputLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip(err)
	}
	for name, script := range map[string]string{
		"stderr": `head -c 3000000 /dev/zero | tr '\0' x >&2`,
		"stdout": `head -c 20000000 /dev/zero | tr '\0' x`,
	} {
		t.Run(name, func(t *testing.T) {
			c := NewClient(sh, []string{"-c", script + "; read -r _"}, nil)
			exited := make(chan error, 1)
			c.OnExit = func(err error) { exited <- err }
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-exited:
			case <-time.After(10 * time.Second):
				c.Kill()
				t.Fatal("worker blocked on its output")
			}
		})
	}
}
