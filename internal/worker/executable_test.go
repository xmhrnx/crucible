//go:build !windows

package worker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheExecutable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Crucible", "workers")
	cache := func(image string) string {
		t.Helper()
		path, err := CacheExecutable(dir, []byte(image))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != image {
			t.Fatalf("cached worker = %q, %v", got, err)
		}
		info, err := os.Lstat(path)
		if err != nil || info.Mode() != 0o700 {
			t.Fatalf("expected private executable, got %v, %v", info, err)
		}
		return path
	}
	path := cache("worker1")
	before, _ := os.Stat(path)
	after, _ := os.Stat(cache("worker1"))
	if !os.SameFile(before, after) {
		t.Fatal("rewrote an intact executable")
	}
	if path == cache("worker2") {
		t.Fatal("two builds share an executable")
	}
	if err := os.WriteFile(path, []byte("changed"), 0o700); err != nil {
		t.Fatal(err)
	}
	cache("worker1")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "other")
	if err := os.WriteFile(target, []byte("other"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	cache("worker1")
	if data, err := os.ReadFile(target); err != nil || string(data) != "other" {
		t.Fatal("overwrote symlink target")
	}
}
