// Package editor is the manifest editor: a form view and a raw JSON view
// of the same manifest, kept in sync, with validation next to each field.
package editor

import (
	"fmt"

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
	// Disk is the file as the library last read it, to tell a change made
	// elsewhere from the library not having caught up with a save yet.
	Disk   string
	Rev    int
	Issues manifest.Issues
	// FileIssues are missing-file and header findings from the last
	// saved version (the editor doesn't stat files on every keystroke).
	FileIssues manifest.Issues
	// ParseErr is set while the JSON tab holds text that doesn't parse;
	// the last good manifest is kept until parsing succeeds.
	ParseErr error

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
	d := &Draft{Path: doc.Path, JSON: string(doc.Raw), Saved: string(doc.Raw), Disk: string(doc.Raw)}
	if doc.Manifest != nil {
		d.M = manifest.Clone(doc.Manifest)
		if d.M.EngineOptions == nil {
			d.M.EngineOptions = &engine.Options{}
		}
	} else {
		d.ParseErr = doc.ParseErr
	}
	d.validate()
	// Older wizards saved optional encoder slots with empty paths, which
	// fail validation; drop them so a save fixes the file.
	if d.M != nil && manifest.PruneEmptyOptional(d.M) {
		d.Changed()
	}
	return d
}

// reload keeps the section on a revert or disk change. Give the refreshed
// controls new keys so cached inputs cannot retain the discarded edits.
func (d *Draft) reload(doc *manifest.Doc) *Draft {
	next := NewDraft(doc)
	if d != nil {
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
	data, err := manifest.Encode(d.M)
	if err != nil {
		d.ParseErr = err
		return
	}
	d.JSON, d.ParseErr = string(data), nil
	// An edit that leaves the manifest as saved keeps the saved text, so
	// hand formatting isn't flagged as a change.
	if saved, err := manifest.Parse([]byte(d.Saved)); err == nil {
		if again, err := manifest.Encode(saved); err == nil && string(again) == d.JSON {
			d.JSON = d.Saved
		}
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

// Save writes the JSON text as it is (so formatting typed in the JSON tab
// is kept).
func (d *Draft) Save() error {
	if d.ParseErr != nil {
		return fmt.Errorf("fix the JSON first: %w", d.ParseErr)
	}
	if err := manifest.WriteAtomic(d.Path, []byte(d.JSON)); err != nil {
		return err
	}
	d.Saved = d.JSON
	return nil
}
