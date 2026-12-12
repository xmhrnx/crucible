package library

import (
	"testing"

	"crucible/examples"
	"crucible/internal/manifest"
)

func TestLocalModelRoles(t *testing.T) {
	files, err := examples.Templates.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := examples.Templates.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		m, err := manifest.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, slot := range manifest.Slots(m) {
			for _, path := range slot.Path.Files {
				if role, _ := guessRole(path, 0); role != slot.Role {
					t.Errorf("%s identified as %q, want %q", path, role, slot.Role)
				}
			}
		}
	}
}
