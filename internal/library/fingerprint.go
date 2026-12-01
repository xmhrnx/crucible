package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/manifest"
)

// Fingerprint summarises what an entry depends on: its manifest file and
// the model files it names (size and modification time, or absent). It
// changes when the manifest is edited or replaced on disk, or a model file
// appears, disappears or is rewritten, so the entry can be re-checked.
func Fingerprint(e *Entry) string {
	var b strings.Builder
	stamp := func(path string) {
		st, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(&b, "%s:-;", path)
			return
		}
		fmt.Fprintf(&b, "%s:%d:%d;", path, st.Size(), st.ModTime().UnixNano())
	}
	stamp(e.Doc.Path)
	if e.Doc.Manifest == nil {
		return b.String()
	}
	base := filepath.Dir(e.Doc.Path)
	for _, s := range manifest.Slots(e.Doc.Manifest) {
		files, err := s.Path.Expand(base)
		if err != nil || len(files) == 0 {
			fmt.Fprintf(&b, "%s:none;", s.Pointer)
			continue
		}
		for _, f := range files {
			stamp(f)
		}
	}
	return b.String()
}
