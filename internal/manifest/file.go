package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"crucible/internal/engine"
)

// Doc is a manifest together with where it lives.
type Doc struct {
	Path     string    // absolute path of the .json file
	Manifest *Manifest // nil when the file doesn't parse
	Raw      []byte    // the file's bytes as last read or saved
	ParseErr error
}

// Dir is the folder relative component paths resolve against.
func (d *Doc) Dir() string { return filepath.Dir(d.Path) }

// Load reads and parses a manifest file. A file that doesn't parse still
// returns a Doc (with ParseErr) so the library can show it as broken.
func Load(path string) (*Doc, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	doc := &Doc{Path: abs, Raw: raw}
	doc.Manifest, doc.ParseErr = Parse(raw)
	return doc, nil
}

// Parse decodes manifest JSON, rejecting unknown fields.
func Parse(raw []byte) (*Manifest, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m *Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if m == nil || len(bytes.TrimSpace(raw[dec.InputOffset():])) != 0 {
		return nil, errors.New("invalid JSON: expected one complete manifest object")
	}
	normalizeModel(m)
	return m, nil
}

// normalizeModel reads a components.model path on an architecture without
// single-file checkpoints as the diffusion model it can only be. The
// editor's MLX folder field once moved the diffusion model there.
func normalizeModel(m *Manifest) {
	c := &m.Components
	if caps, ok := engine.Lookup(m.Architecture); ok && !caps.SingleFile && c.Model != nil && c.DiffusionModel == nil {
		c.DiffusionModel, c.Model = c.Model, nil
	}
}

// Encode writes a manifest as indented JSON with a trailing newline.
func Encode(m *Manifest) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save writes the manifest atomically (temp file + rename).
func Save(path string, m *Manifest) ([]byte, error) {
	data, err := Encode(m)
	if err != nil {
		return nil, err
	}
	return data, WriteAtomic(path, data)
}

// WriteAtomic writes data to path through a temp file in the same folder.
func WriteAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Clone deep-copies a manifest through JSON.
func Clone(m *Manifest) *Manifest {
	data, err := Encode(m)
	if err != nil {
		return m
	}
	c, err := Parse(data)
	if err != nil {
		return m
	}
	return c
}
