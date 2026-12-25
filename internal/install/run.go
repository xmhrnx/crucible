package install

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"crucible/internal/procattr"
)

// run runs a program, passing its output to the progress log line by
// line, with env added to the app's environment.
func run(ctx context.Context, p *Progress, env []string, exe string, args ...string) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	procattr.Hide(cmd)
	cmd.Env = append(os.Environ(), env...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var last []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			p.log(line)
			if last = append(last, line); len(last) > 3 {
				last = last[1:]
			}
		}
		// The scanner stops at an overlong line; keep reading so the
		// program never blocks on its output.
		_, _ = io.Copy(io.Discard, pr)
	}()
	err := cmd.Run()
	_ = pw.Close() // a pipe writer's Close never fails
	<-done
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s failed (%w): %s", exe, err, strings.Join(last, " · "))
	}
	return nil
}

// output runs a program and returns its standard output.
func output(ctx context.Context, exe string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	procattr.Hide(cmd)
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}
