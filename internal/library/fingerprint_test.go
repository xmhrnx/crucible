package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFingerprint(t *testing.T) {
	dir := t.TempDir()
	mpath := filepath.Join(dir, "m.json")
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(mpath, `{"schema_version": 1, "id": "m", "name": "m", "architecture": "sd1", "tasks": ["generate"],
	  "components": {"model": {"path": "model.safetensors"}}, "inputs": []}`)
	e := LoadEntry(mpath, false)
	if e == nil || e.Doc.Manifest == nil {
		t.Fatal("manifest didn't load")
	}
	before := Fingerprint(e)
	write(filepath.Join(dir, "model.safetensors"), "weights")
	added := Fingerprint(e)
	if added == before {
		t.Fatal("a model file appearing didn't change the fingerprint")
	}
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(mpath, later, later); err != nil {
		t.Fatal(err)
	}
	if Fingerprint(e) == added {
		t.Fatal("the manifest changing on disk didn't change the fingerprint")
	}
}
