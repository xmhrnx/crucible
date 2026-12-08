package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
)

// PathSpec is a component path: one file, shards, or a folder + glob.
type PathSpec struct {
	Files     []string // one entry for a single file
	Dir       string
	Glob      string
	Recursive bool
	sharded   bool // written as an array even with one entry
}

// File returns a PathSpec for one file.
func File(p string) PathSpec { return PathSpec{Files: []string{p}} }

// IsDir reports whether the spec is a folder + glob.
func (p PathSpec) IsDir() bool { return p.Dir != "" }

// IsEmpty reports whether no path is set.
func (p PathSpec) IsEmpty() bool { return p.Dir == "" && (len(p.Files) == 0 || p.Files[0] == "") }

// String is a short human form.
func (p PathSpec) String() string {
	switch {
	case p.IsDir():
		return p.Dir + "/" + p.glob()
	case len(p.Files) == 1:
		return p.Files[0]
	case len(p.Files) > 1:
		return fmt.Sprintf("%s (+%d shards)", p.Files[0], len(p.Files)-1)
	}
	return ""
}

func (p PathSpec) glob() string {
	if p.Glob == "" {
		return "*"
	}
	return p.Glob
}

// MarshalJSON writes the shortest shape that keeps the meaning.
func (p PathSpec) MarshalJSON() ([]byte, error) {
	if p.IsDir() {
		type dir struct {
			Dir       string `json:"dir"`
			Glob      string `json:"glob,omitempty"`
			Recursive bool   `json:"recursive,omitempty"`
		}
		return json.Marshal(dir{p.Dir, p.Glob, p.Recursive})
	}
	if len(p.Files) == 1 && !p.sharded {
		return json.Marshal(p.Files[0])
	}
	if p.Files == nil {
		return json.Marshal("")
	}
	return json.Marshal(p.Files)
}

// UnmarshalJSON accepts a string, an array of strings or {dir, glob, recursive}.
func (p *PathSpec) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*p = PathSpec{Files: []string{s}}
		return nil
	}
	var list []string
	if json.Unmarshal(b, &list) == nil {
		*p = PathSpec{Files: list, sharded: true}
		return nil
	}
	var d struct {
		Dir       string `json:"dir"`
		Glob      string `json:"glob"`
		Recursive bool   `json:"recursive"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return errors.New("path must be a string, an array of strings or {dir, glob}")
	}
	*p = PathSpec{Dir: d.Dir, Glob: d.Glob, Recursive: d.Recursive}
	return nil
}

// ComponentList is a component or an array of them (vae).
type ComponentList struct {
	Items []Component
	array bool
}

// One returns a list of one component written as an object.
func One(c Component) ComponentList { return ComponentList{Items: []Component{c}} }

// MarshalJSON writes an object for one item, an array otherwise.
func (l ComponentList) MarshalJSON() ([]byte, error) {
	if len(l.Items) == 1 && !l.array {
		return json.Marshal(l.Items[0])
	}
	return json.Marshal(l.Items)
}

// UnmarshalJSON accepts an object or an array.
func (l *ComponentList) UnmarshalJSON(b []byte) error {
	var one Component
	if err := json.Unmarshal(b, &one); err == nil {
		*l = ComponentList{Items: []Component{one}}
		return nil
	}
	var many []Component
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*l = ComponentList{Items: many, array: true}
	return nil
}

// IsZero lets "omitempty"-aware code skip an empty list.
func (l ComponentList) IsZero() bool { return len(l.Items) == 0 }

// Bind is one bind target, or two for size inputs.
type Bind []string

// MarshalJSON writes a string for one target.
func (b Bind) MarshalJSON() ([]byte, error) {
	if len(b) == 1 {
		return json.Marshal(b[0])
	}
	return json.Marshal([]string(b))
}

// UnmarshalJSON accepts a string or an array.
func (b *Bind) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) == nil {
		*b = Bind{s}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return errors.New("bind must be a string or an array of strings")
	}
	*b = list
	return nil
}

// First returns the first target, or "".
func (b Bind) First() string {
	if len(b) == 0 {
		return ""
	}
	return b[0]
}

// EnumOption is an enum choice, written as a string when it has no label.
type EnumOption struct {
	Value string
	Label string
}

// Display returns the label, or the value.
func (o EnumOption) Display() string {
	if o.Label != "" {
		return o.Label
	}
	return o.Value
}

// MarshalJSON writes a bare string when there's no label.
func (o EnumOption) MarshalJSON() ([]byte, error) {
	if o.Label == "" {
		return json.Marshal(o.Value)
	}
	return json.Marshal(struct {
		Value string `json:"value"`
		Label string `json:"label"`
	}{o.Value, o.Label})
}

// UnmarshalJSON accepts a string or {value, label}.
func (o *EnumOption) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*o = EnumOption{Value: s}
		return nil
	}
	var v struct {
		Value string `json:"value"`
		Label string `json:"label"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*o = EnumOption{v.Value, v.Label}
	return nil
}

// IsZero lets an empty path be left out of the JSON (omitzero).
func (p PathSpec) IsZero() bool { return p.IsEmpty() }
