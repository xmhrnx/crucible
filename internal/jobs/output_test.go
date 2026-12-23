package jobs

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestFinalizePNG(t *testing.T) {
	dir := t.TempDir()
	raw := filepath.Join(dir, "raw.png")
	dest := filepath.Join(dir, "output", "saved.png")
	rec := Record{Seed: 42}
	if err := os.WriteFile(raw, []byte("bad PNG"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Finalize(raw, dest, rec); err == nil {
		t.Fatal("invalid PNG was saved")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("partial output left behind")
	}
	if data, err := os.ReadFile(raw); err != nil || string(data) != "bad PNG" {
		t.Fatal("lost worker output on failed save")
	}
	f, err := os.Create(raw)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := Finalize(raw, dest, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(raw); !os.IsNotExist(err) {
		t.Fatal("worker file left behind after successful save")
	}
	if err := os.WriteFile(raw, []byte("retry"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Finalize(raw, dest, Record{}); !os.IsExist(err) {
		t.Fatalf("expected collision error, got %v", err)
	}
	if got, err := ReadRecord(dest); err != nil || got.Seed != rec.Seed {
		t.Fatalf("read seed %d, %v", got.Seed, err)
	}
}
