// Package library keeps the list of manifest files from the manifest
// folders, with their validation results, and does file operations on
// them (create, duplicate, rename, delete to trash, export).
package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"crucible/internal/manifest"
)

// Entry is one manifest file in the library.
type Entry struct {
	Doc     *manifest.Doc
	Issues  manifest.Issues
	Checked bool // files were checked (not just the schema)
	ModTime time.Time
}

// Name is the display name, or the file name when the manifest is broken.
func (e *Entry) Name() string {
	if e.Doc.Manifest != nil && e.Doc.Manifest.Name != "" {
		return e.Doc.Manifest.Name
	}
	return strings.TrimSuffix(filepath.Base(e.Doc.Path), ".json")
}

// Arch is the architecture, or "".
func (e *Entry) Arch() string {
	if e.Doc.Manifest == nil {
		return ""
	}
	return e.Doc.Manifest.Architecture
}

// Valid reports whether the manifest has no errors.
func (e *Entry) Valid() bool { return !e.Issues.HasErrors() }

// Scan reads every *.json in the folders (not recursive, skipping the
// trash) and validates the schema; CheckFiles adds the slower file checks.
func Scan(folders []string) []*Entry {
	var out []*Entry
	seen := map[string]bool{}
	for _, dir := range folders {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, p := range matches {
			abs, _ := filepath.Abs(p)
			if seen[abs] {
				continue
			}
			seen[abs] = true
			if e := LoadEntry(abs, false); e != nil {
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name()) < strings.ToLower(out[j].Name()) })
	return out
}

// LoadEntry reads and validates one manifest file.
func LoadEntry(path string, checkFiles bool) *Entry {
	doc, err := manifest.Load(path)
	if err != nil {
		return nil
	}
	e := &Entry{Doc: doc, Issues: manifest.Validate(doc, checkFiles), Checked: checkFiles}
	if st, err := os.Stat(path); err == nil {
		e.ModTime = st.ModTime()
	}
	return e
}

// NewPath picks a free file name for a manifest id in dir.
func NewPath(dir, id string) string {
	base := filepath.Join(dir, id+".json")
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return base
	}
	for i := 2; ; i++ {
		p := filepath.Join(dir, fmt.Sprintf("%s-%d.json", id, i))
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
	}
}

// Duplicate copies a manifest next to itself with a new id and name.
func Duplicate(doc *manifest.Doc) (string, error) {
	if doc.Manifest == nil {
		return "", errors.New("can't duplicate a manifest that doesn't parse")
	}
	m := manifest.Clone(doc.Manifest)
	m.ID += "-copy"
	m.Name += " (copy)"
	p := NewPath(doc.Dir(), m.ID)
	_, err := manifest.Save(p, m)
	return p, err
}

// Rename changes a manifest's display name and its file name.
func Rename(doc *manifest.Doc, name string) (string, error) {
	if doc.Manifest == nil {
		return "", errors.New("can't rename a manifest that doesn't parse")
	}
	m := manifest.Clone(doc.Manifest)
	m.Name = name
	p := doc.Path
	if slug := Slug(name); slug != "" {
		if np := filepath.Join(doc.Dir(), slug+".json"); np != doc.Path {
			p = NewPath(doc.Dir(), slug)
		}
	}
	if _, err := manifest.Save(p, m); err != nil {
		return "", err
	}
	if p != doc.Path {
		return p, os.Remove(doc.Path)
	}
	return p, nil
}

// Trash moves a manifest into a .trash folder beside it.
func Trash(path string) error {
	dir := filepath.Join(filepath.Dir(path), ".trash")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(dir, time.Now().Format("20060102-150405-")+filepath.Base(path))
	return os.Rename(path, dest)
}

// Export writes a copy whose component paths are relative to root.
func Export(doc *manifest.Doc, root, dest string) error {
	if doc.Manifest == nil {
		return errors.New("can't export a manifest that doesn't parse")
	}
	m := manifest.Clone(doc.Manifest)
	rel := func(p manifest.PathSpec) manifest.PathSpec {
		if p.IsDir() {
			p.Dir = manifest.Relativize(root, manifest.ResolvePath(doc.Dir(), p.Dir))
			return p
		}
		for i, f := range p.Files {
			p.Files[i] = manifest.Relativize(root, manifest.ResolvePath(doc.Dir(), f))
		}
		return p
	}
	c := &m.Components
	if c.Model != nil {
		c.Model.Path = rel(c.Model.Path)
	}
	if c.DiffusionModel != nil {
		c.DiffusionModel.Path = rel(c.DiffusionModel.Path)
	}
	for i := range c.VAE.Items {
		c.VAE.Items[i].Path = rel(c.VAE.Items[i].Path)
	}
	for i := range c.TextEncoders {
		c.TextEncoders[i].Path = rel(c.TextEncoders[i].Path)
	}
	if c.AudioVAE != nil {
		c.AudioVAE.Path = rel(c.AudioVAE.Path)
	}
	if c.PreviewDecoder != nil {
		c.PreviewDecoder.Path = rel(c.PreviewDecoder.Path)
	}
	if c.Upscaler != nil {
		c.Upscaler.Path = rel(c.Upscaler.Path)
	}
	for i := range c.Detectors {
		if c.Detectors[i].Path != "" {
			c.Detectors[i].Path = rel(manifest.File(c.Detectors[i].Path)).Files[0]
		}
	}
	for i := range c.LoRAs {
		c.LoRAs[i].Path = rel(manifest.File(c.LoRAs[i].Path)).Files[0]
	}
	_, err := manifest.Save(dest, m)
	return err
}

// Slug turns a name into a manifest id.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
