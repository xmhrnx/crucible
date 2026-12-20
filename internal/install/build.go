package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/enginedir"
)

// Stage at the final path. Moving a virtualenv after creating it breaks
// the absolute paths in its launchers. Only switch the pointer after the
// candidate has passed the worker probe.
func stage(ctx context.Context, engine string, prepare func(string) error) error {
	base := filepath.Join(enginedir.Root(), engine)
	if err := os.MkdirAll(base, 0755); err != nil {
		return err
	}
	old := enginedir.Active(engine)
	dir, err := os.MkdirTemp(base, "build-")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(dir)
		}
	}()
	if err := prepare(dir); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if old != enginedir.Active(engine) {
		return errors.New("the active engine changed during installation")
	}
	if versionAt(engine, old) != "" {
		name, err := filepath.Rel(base, old)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "previous"), []byte(name), 0600); err != nil {
			return err
		}
	}
	if err := activate(base, filepath.Base(dir)); err != nil {
		return err
	}
	committed = true
	// Keep the immediate predecessor. Only retire folders created by
	// this installer, never the original environment or a custom build.
	if old != "" {
		prev := enginedir.ReadInfo(old, "previous")
		if obsolete := enginedir.Build(engine, prev); strings.HasPrefix(prev, "build-") && obsolete != "" && obsolete != old && obsolete != dir {
			os.RemoveAll(obsolete)
		}
	}
	return nil
}

func activate(base, name string) error {
	tmp, err := os.CreateTemp(base, ".current-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(name + "\n")
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(base, "current"))
}

func versionAt(engine, dir string) string {
	if dir == "" {
		return ""
	}
	if engine == "sdcpp" {
		return enginedir.ReadInfo(dir, "commit")
	}
	if _, err := os.Stat(venvPython(dir)); err != nil {
		return ""
	}
	return enginedir.ReadInfo(dir, "version")
}

// PreviousVersion is empty when there is no retained, complete build.
func PreviousVersion(engine string) string {
	dir := enginedir.Active(engine)
	if dir == "" {
		return ""
	}
	return versionAt(engine, enginedir.Build(engine, enginedir.ReadInfo(dir, "previous")))
}

func Rollback(ctx context.Context, engine string, p *Progress) error {
	current := enginedir.Active(engine)
	if current == "" {
		return errors.New("no active engine")
	}
	name := enginedir.ReadInfo(current, "previous")
	dir := enginedir.Build(engine, name)
	version := versionAt(engine, dir)
	if version == "" {
		return errors.New("previous build is missing")
	}
	if err := probe(ctx, engine, dir, version, p); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if enginedir.Active(engine) != current {
		return fmt.Errorf("the active %s build changed", engine)
	}
	return activate(filepath.Join(enginedir.Root(), engine), name)
}
