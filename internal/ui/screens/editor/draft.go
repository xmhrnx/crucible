// Package editor is the manifest editor: a form view and a raw JSON view
// of the same manifest, kept in sync, with validation next to each field.
package editor

import (
	"fmt"
	"time"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// Draft is a manifest being edited. Form edits change M and re-encode the
// JSON; JSON edits re-parse into M and bump Rev so the form rebuilds.
type Draft struct {
	Path  string
	M     *manifest.Manifest
	JSON  string
	Saved string
	// Canonical form of the saved text, computed once per save so typing
	// does not have to parse and re-encode the original on every edit.
	canonical string
	Rev       int
	Issues    manifest.Issues
	// FileIssues are missing-file and header findings from the last
	// saved version (the editor doesn't stat files on every keystroke).
	FileIssues manifest.Issues
	// ParseErr is set while the JSON tab holds text that doesn't parse;
	// the last good manifest is kept until parsing succeeds.
	ParseErr error
	saveErr  error
	timer    *time.Timer
	change   uint64
	onEdit   func(*Draft)

	// Keep navigation local to this draft, outside the saved manifest.
	section  int
	expanded []bool
}

// Track rows by position because an input ID can change while typing.
func (d *Draft) openInputs() []bool {
	if len(d.expanded) != len(d.M.Inputs) {
		d.expanded = make([]bool, len(d.M.Inputs))
	}
	return d.expanded
}

// NewDraft starts editing a document.
func NewDraft(doc *manifest.Doc) *Draft {
	d := &Draft{Path: doc.Path, JSON: string(doc.Raw), Saved: string(doc.Raw)}
	if doc.Manifest != nil {
		d.M = manifest.Clone(doc.Manifest)
		if d.M.EngineOptions == nil {
			d.M.EngineOptions = &engine.Options{}
		}
		// Ignore empty optional slots from older wizards in the form.
		// Only write the cleanup along with an actual edit.
		manifest.PruneEmptyOptional(d.M)
		d.rememberSaved()
	} else {
		d.ParseErr = doc.ParseErr
	}
	d.validate()
	return d
}

// reload keeps the section on a revert or disk change. Give the refreshed
// controls new keys so cached inputs cannot retain the discarded edits.
func (d *Draft) reload(doc *manifest.Doc) *Draft {
	next := NewDraft(doc)
	if d != nil {
		d.cancelSave()
		d.onEdit = nil
		next.section = d.section
		next.Rev = d.Rev + 1
	}
	return next
}

// Key identifies the draft's current revision for keyed form controls.
func (d *Draft) Key(pointer string) string { return fmt.Sprintf("%s#%d%s", d.Path, d.Rev, pointer) }

// Dirty reports unsaved changes.
func (d *Draft) Dirty() bool { return d.JSON != d.Saved }

// Changed re-encodes the JSON after a form edit and revalidates.
func (d *Draft) Changed() {
	if d.M == nil {
		return
	}
	defer d.changed()
	data, err := manifest.Encode(d.M)
	if err != nil {
		d.ParseErr = err
		return
	}
	d.JSON, d.ParseErr = string(data), nil
	// An edit that leaves the manifest as saved keeps the saved text, so
	// hand formatting isn't flagged as a change.
	if d.JSON == d.canonical {
		d.JSON = d.Saved
	}
	d.validate()
}

// Structural is Changed for edits that add, remove or reorder rows: the
// form rebuilds.
func (d *Draft) Structural() {
	d.Changed()
	d.Rev++
}

// SetJSON takes text from the JSON tab.
func (d *Draft) SetJSON(text string) {
	defer d.changed()
	d.JSON = text
	m, err := manifest.Parse([]byte(text))
	d.ParseErr = err
	if err == nil {
		if m.EngineOptions == nil {
			m.EngineOptions = &engine.Options{}
		}
		d.M = m
		d.expanded = nil
		d.Rev++
	}
	d.validate()
}

func (d *Draft) validate() {
	doc := &manifest.Doc{Path: d.Path, Raw: []byte(d.JSON), Manifest: d.M, ParseErr: d.ParseErr}
	d.Issues = manifest.Validate(doc, false)
}

// AllIssues is Issues plus the file findings.
func (d *Draft) AllIssues() manifest.Issues {
	return append(append(manifest.Issues{}, d.Issues...), d.FileIssues...)
}

func (d *Draft) rememberSaved() {
	d.Saved = d.JSON
	encoded, _ := manifest.Encode(d.M)
	d.canonical = string(encoded)
}
