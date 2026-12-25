package install

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"crucible/internal/engine/mlxenv"
	"crucible/internal/engine/torchenv"
	"crucible/internal/procattr"
	"crucible/internal/worker"
)

// Use a separate process so missing DLLs, incompatible drivers and
// native startup failures cannot crash the UI or a running generation.
func probe(ctx context.Context, engine, dir, version string, p *Progress) error {
	p.step("Testing the new worker")
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var exe string
	var args, env []string
	switch engine {
	case "torch":
		exe, args, env = (torchenv.Env{Dir: dir, Worker: dir, Version: version}).Command()
	case "mlx":
		exe, args, env = (mlxenv.Env{Dir: dir, Version: version}).Command()
	case "sdcpp":
		var err error
		exe, err = os.Executable()
		if err != nil {
			return err
		}
		args = []string{"--worker", "--backend", "sdcpp"}
		env = []string{"CRUCIBLE_SDCPP_DIR=" + dir}
	default:
		return errors.New("unknown engine")
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	procattr.Hide(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Env = append(cmd.Env, "CRUCIBLE_ENGINE_PROBE=1", "HF_HUB_OFFLINE=1", "PYTHONNOUSERSITE=1")
	cmd.Stdin = strings.NewReader(fmt.Sprintf("{\"type\":\"hello\",\"id\":\"test\",\"protocol\":%d}\n{\"type\":\"shutdown\"}\n", worker.ProtocolVersion))
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			msg := strings.TrimSpace(string(exit.Stderr))
			if msg != "" {
				return fmt.Errorf("worker test failed: %s", msg[max(0, len(msg)-600):])
			}
		}
		return fmt.Errorf("worker test failed: %w", err)
	}
	return verifyReady(out, engine, version)
}

func verifyReady(out []byte, engine, version string) error {
	for line := range bytes.Lines(out) {
		var ev worker.Event
		if json.Unmarshal(line, &ev) != nil || ev.Type != worker.EvReady || ev.ID != "test" {
			continue
		}
		if ev.Backend == engine && ev.Protocol == worker.ProtocolVersion && ev.SDCppCommit == version {
			return nil
		}
		return fmt.Errorf("incompatible worker response for %s %s", engine, version)
	}
	return errors.New("worker did not confirm compatibility")
}
