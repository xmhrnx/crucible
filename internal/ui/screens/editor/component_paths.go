package editor

import (
	"slices"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

func pathOf(c *manifest.Component) manifest.PathSpec {
	if c == nil {
		return manifest.PathSpec{}
	}
	return c.Path
}

// setPath sets a component's path, dropping the component when emptied.
func setPath(c *manifest.Component, p manifest.PathSpec) *manifest.Component {
	if p.IsEmpty() {
		return nil
	}
	if c == nil {
		c = &manifest.Component{}
	}
	c.Path = p
	return c
}

func encoderIndex(m *manifest.Manifest, role string) int {
	for i, te := range m.Components.TextEncoders {
		if te.Role == role {
			return i
		}
	}
	return -1
}

func required(caps engine.Capability, role string) bool {
	return slices.Contains(caps.RequiredRoles, role)
}

func optionalPath(c *manifest.Component, p manifest.PathSpec) *manifest.Component {
	c = setPath(c, p)
	if c != nil {
		c.Optional = true
	}
	return c
}

func firstPath(list manifest.ComponentList) manifest.PathSpec {
	if len(list.Items) == 0 {
		return manifest.PathSpec{}
	}
	return list.Items[0].Path
}

func setFirstPath(list *manifest.ComponentList, p manifest.PathSpec) {
	if p.IsEmpty() {
		*list = manifest.ComponentList{}
		return
	}
	if len(list.Items) == 0 {
		*list = manifest.One(manifest.Component{})
	}
	list.Items[0].Path = p
}

func encoderPath(m *manifest.Manifest, role string) manifest.PathSpec {
	if i := encoderIndex(m, role); i >= 0 {
		return m.Components.TextEncoders[i].Path
	}
	return manifest.PathSpec{}
}

func setEncoderPath(m *manifest.Manifest, role string, optional bool, path manifest.PathSpec) {
	c := &m.Components
	i := encoderIndex(m, role)
	switch {
	case i >= 0 && path.IsEmpty() && optional:
		c.TextEncoders = slices.Delete(c.TextEncoders, i, i+1)
	case i >= 0:
		c.TextEncoders[i].Path = path
	case !path.IsEmpty():
		c.TextEncoders = append(c.TextEncoders, manifest.TextEncoder{Role: role, Path: path, Optional: optional})
	}
}
