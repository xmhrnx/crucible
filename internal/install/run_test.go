package install

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// An installer that prints a very long line must still finish.
func TestRunLongLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), &Progress{}, nil, sh, "-c", `head -c 3000000 /dev/zero | tr '\0' x`)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run blocked on the program's output")
	}
}
