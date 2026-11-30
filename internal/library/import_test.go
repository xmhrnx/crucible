package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportResolvesRelativePaths(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	data, err := os.ReadFile("../../examples/flux-dev.json")
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(src, "flux.json")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Import(in, dst)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	want := filepath.ToSlash(filepath.Join(src, "models/flux/ae.safetensors"))
	if !strings.Contains(string(got), want) {
		t.Errorf("vae path not resolved to %s:\n%s", want, got)
	}
}
