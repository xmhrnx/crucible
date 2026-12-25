package settings

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestRemoteMigrationAndUpdate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"remote":{"provider":"images","url":"https://example.org/v1","models":"image-model"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadMobile(dir)
	if err != nil || len(s.Remotes) != 1 || s.Remote.URL != "" || s.Remotes[0].Credential || s.Remotes[0].Models != "image-model" {
		t.Fatal("legacy migration failed", err)
	}
	p := s.Remotes[0]
	p.Name = "Cloud"
	if err := s.ReplaceRemote(p.ID, p); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceRemote("", RemoteProfile{ID: "another", Name: "cloud"}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	s, err = LoadMobile(dir)
	if err != nil || len(s.Remotes) != 1 || s.Remotes[0] != p {
		t.Fatal("saved edit lost", err)
	}
}

func TestSaveIsPrivateAndAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Settings{Theme: "light", path: path}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Error("saved in place: a crash while writing would lose the settings")
	}
	if runtime.GOOS != "windows" && after.Mode().Perm() != 0o600 {
		t.Errorf("settings hold a password hash but are %v", after.Mode().Perm())
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("temporary files left behind: %v", files)
	}
	if got, err := load(dir, &Settings{}); err != nil || got.Theme != "light" {
		t.Errorf("reloaded %+v, %v", got, err)
	}
}
