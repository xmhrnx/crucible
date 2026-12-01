package manifest

import (
	"fmt"
	"sort"
	"strings"
)

// Severity of a validation issue.
type Severity int

// Severities, from least to most serious.
const (
	Warning Severity = iota
	Error
)

// Issue is one validation finding, attached to a field by JSON pointer
// ("/components/vae/path", "/inputs/3/bind") so the editor can show it next
// to that field.
type Issue struct {
	Path     string
	Severity Severity
	Message  string
	// Fix names an action the UI can offer ("convert_gguf").
	Fix string
}

func (i Issue) String() string {
	level := "error"
	if i.Severity == Warning {
		level = "warning"
	}
	p := i.Path
	if p == "" {
		p = "/"
	}
	return fmt.Sprintf("%s %s: %s", level, p, i.Message)
}

// Issues is a validation result.
type Issues []Issue

// HasErrors reports whether any issue is an error.
func (is Issues) HasErrors() bool {
	for _, i := range is {
		if i.Severity == Error {
			return true
		}
	}
	return false
}

// Count returns the number of errors and warnings.
func (is Issues) Count() (errors, warnings int) {
	for _, i := range is {
		if i.Severity == Error {
			errors++
		} else {
			warnings++
		}
	}
	return
}

// At returns the issues for a field and the fields under it.
func (is Issues) At(prefix string) Issues {
	var out Issues
	for _, i := range is {
		if i.Path == prefix || strings.HasPrefix(i.Path, prefix+"/") {
			out = append(out, i)
		}
	}
	return out
}

// Exactly returns the issues for exactly this field.
func (is Issues) Exactly(path string) Issues {
	var out Issues
	for _, i := range is {
		if i.Path == path {
			out = append(out, i)
		}
	}
	return out
}

// Sorted orders issues by severity, then path.
func (is Issues) Sorted() Issues {
	out := append(Issues{}, is...)
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Severity != out[b].Severity {
			return out[a].Severity > out[b].Severity
		}
		return out[a].Path < out[b].Path
	})
	return out
}

func (is *Issues) add(sev Severity, path, format string, args ...any) {
	*is = append(*is, Issue{Path: path, Severity: sev, Message: fmt.Sprintf(format, args...)})
}

// Without drops the issues with a fix.
func (is Issues) Without(fix string) Issues {
	var out Issues
	for _, i := range is {
		if i.Fix != fix {
			out = append(out, i)
		}
	}
	return out
}
