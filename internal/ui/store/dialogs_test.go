package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestCopyPicked(t *testing.T) {
	dir := t.TempDir()
	for _, content := range []string{"first", "second"} {
		path, err := copyPicked(dir, "../../photo.png", strings.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(path) != "photo.png" || filepath.Dir(filepath.Dir(path)) != dir {
			t.Fatalf("unsafe pick path %q", path)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != content {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	if _, err := copyPicked(dir, "broken", iotest.ErrReader(io.ErrUnexpectedEOF)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if dirs, err := os.ReadDir(dir); err != nil || len(dirs) != 2 {
		t.Fatalf("expected two isolated complete picks, got %v, %v", dirs, err)
	}
}
