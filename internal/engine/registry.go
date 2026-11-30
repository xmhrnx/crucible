package engine

import (
	"fmt"
	"sort"
)

var backends = map[string]func() (Backend, error){}

// Register makes a backend available by name; backends register from
// init in their own packages.
func Register(name string, open func() (Backend, error)) { backends[name] = open }

// Open creates a backend. "auto" picks sdcpp when this build has it and
// the demo backend otherwise.
func Open(name string) (Backend, error) {
	if name == "" || name == "auto" {
		name = "sdcpp"
		if _, ok := backends[name]; !ok {
			name = "demo"
		}
	}
	open, ok := backends[name]
	if !ok {
		return nil, fmt.Errorf("backend %q isn't in this build (have: %v)", name, Available())
	}
	return open()
}

// Available lists the backends in this build.
func Available() []string {
	out := make([]string, 0, len(backends))
	for k := range backends {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
