package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateLeavesAppBundle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	bundle := filepath.Join(home, "dist/macos/Crucible.app/Contents/MacOS/manifests")
	if err := os.MkdirAll(bundle, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "qwen.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Defaults()
	s.ManifestFolders = []string{bundle, "/other/folder"}
	s.migrate()
	if len(s.ManifestFolders) != 2 || s.ManifestFolders[0] != DefaultManifestDir() || s.ManifestFolders[1] != "/other/folder" {
		t.Fatalf("folders %v", s.ManifestFolders)
	}
	if _, err := os.Stat(filepath.Join(DefaultManifestDir(), "qwen.json")); err != nil {
		t.Fatalf("manifest not copied: %v", err)
	}
}
