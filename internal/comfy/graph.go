// Package comfy reads ComfyUI workflows (the editor's workflow JSON, the
// API prompt JSON, or a PNG ComfyUI saved them in) and turns the image
// pipeline in them into a Crucible manifest, with a report of what didn't
// carry over.
package comfy

import (
	"fmt"
	"strconv"
)

// Link points at an output of another node.
type Link struct {
	From string
	Slot int
}

// Node is one node with its inputs by name: a Link, or a literal widget
// value (string, float64, bool, …).
type Node struct {
	ID     string
	Type   string
	Title  string
	Inputs map[string]any
	// Bypassed nodes pass their inputs through (editor mode 4).
	Bypassed bool
	// In the editor format: input names in slot order and output types,
	// for bypassing and subgraph wiring.
	inputOrder  []string
	inputTypes  []string
	outputTypes []string
	// subOut maps a subgraph instance's output slots to the node inside
	// that produces them.
	subOut map[int]Link
}

// Graph is a workflow's nodes by id.
type Graph struct {
	Nodes map[string]*Node
}

const maxHops = 256

// Source follows a link to the node that really produces the value,
// through reroutes, bypassed nodes and subgraph boundaries. It returns nil
// when the input is a literal or unconnected.
func (g *Graph) Source(v any) (*Node, int) {
	l, ok := v.(Link)
	for hops := 0; ok && hops < maxHops; hops++ {
		n := g.Nodes[l.From]
		if n == nil {
			return nil, 0
		}
		switch {
		case n.subOut != nil:
			l, ok = n.subOut[l.Slot]
			continue
		case n.Type == subgraphInput:
			if l.Slot >= len(n.inputOrder) {
				return nil, 0
			}
			l, ok = n.Inputs[n.inputOrder[l.Slot]].(Link)
			continue
		case n.Type == "Reroute" || n.Bypassed:
			next, found := n.passThrough(l.Slot)
			if !found {
				return nil, 0
			}
			l, ok = next, true
			continue
		case n.Type == "ComfySwitchNode":
			l, ok = n.Inputs[g.switchBranch(n)].(Link)
			continue
		case n.Type == "FromBasicPipe" || n.Type == "FromBasicPipe_v2":
			next, found := g.fromPipe(n, l.Slot)
			if !found {
				return nil, 0
			}
			l, ok = next, true
			continue
		}
		return n, l.Slot
	}
	return nil, 0
}

// passThrough is the input a reroute or bypassed node forwards to its
// output slot: the first linked input of the output's type.
func (n *Node) passThrough(slot int) (Link, bool) {
	want := ""
	if slot < len(n.outputTypes) {
		want = n.outputTypes[slot]
	}
	for i, name := range n.inputOrder {
		l, ok := n.Inputs[name].(Link)
		if !ok {
			continue
		}
		if n.Type == "Reroute" || want == "" || want == "*" || (i < len(n.inputTypes) && n.inputTypes[i] == want) {
			return l, true
		}
	}
	for _, v := range n.Inputs {
		if l, ok := v.(Link); ok && n.Type == "Reroute" {
			return l, true
		}
	}
	return Link{}, false
}

// Input returns the node feeding an input, or nil.
func (g *Graph) Input(n *Node, name string) *Node {
	if n == nil {
		return nil
	}
	src, _ := g.Source(n.Inputs[name])
	return src
}

// Value returns an input's literal value, following links to primitive
// and subgraph-input nodes. nil when it comes from a computing node.
func (g *Graph) Value(n *Node, name string) any {
	if n == nil {
		return nil
	}
	v, ok := n.Inputs[name]
	if !ok {
		return nil
	}
	for hops := 0; hops < maxHops; hops++ {
		l, isLink := v.(Link)
		if !isLink {
			return v
		}
		src := g.Nodes[l.From]
		switch {
		case src == nil:
			return nil
		case src.subOut != nil:
			inner, ok := src.subOut[l.Slot]
			if !ok {
				return nil
			}
			v = inner
		case src.Type == subgraphInput:
			if l.Slot >= len(src.inputOrder) {
				return nil
			}
			v = src.Inputs[src.inputOrder[l.Slot]]
		case src.Type == "Reroute" || src.Bypassed:
			next, found := src.passThrough(l.Slot)
			if !found {
				return nil
			}
			v = next
		case isPrimitive(src.Type):
			v = src.Inputs["value"]
		case src.Type == "ComfySwitchNode":
			v = src.Inputs[g.switchBranch(src)]
		default:
			return nil
		}
	}
	return nil
}

func isPrimitive(t string) bool {
	switch t {
	case "PrimitiveNode", "PrimitiveInt", "PrimitiveFloat", "PrimitiveString", "PrimitiveStringMultiline", "PrimitiveBoolean":
		return true
	}
	return false
}

// String, Float and Int read literal inputs with a default.
func (g *Graph) String(n *Node, name, def string) string {
	switch v := g.Value(n, name).(type) {
	case string:
		return v
	case nil:
		return def
	default:
		return fmt.Sprint(v)
	}
}

func (g *Graph) Float(n *Node, name string, def float64) float64 {
	switch v := g.Value(n, name).(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case string:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	case bool:
		if v {
			return 1
		}
		return 0
	}
	return def
}

func (g *Graph) Int(n *Node, name string, def int) int {
	return int(g.Float(n, name, float64(def)))
}

func (g *Graph) Bool(n *Node, name string, def bool) bool {
	switch v := g.Value(n, name).(type) {
	case bool:
		return v
	case string:
		switch v {
		case "enable", "True", "true":
			return true
		case "disable", "False", "false":
			return false
		}
	}
	return def
}

// OfType lists the nodes of the given types.
func (g *Graph) OfType(types ...string) []*Node {
	var out []*Node
	for _, n := range g.Nodes {
		for _, t := range types {
			if n.Type == t && !n.Bypassed {
				out = append(out, n)
			}
		}
	}
	sortNodes(out)
	return out
}

// Upstream counts the nodes n depends on, for picking the main output.
func (g *Graph) Upstream(n *Node) int {
	seen := map[string]bool{}
	var walk func(*Node)
	walk = func(x *Node) {
		if x == nil || seen[x.ID] {
			return
		}
		seen[x.ID] = true
		for name := range x.Inputs {
			src, _ := g.Source(x.Inputs[name])
			walk(src)
		}
	}
	walk(n)
	return len(seen) - 1
}

// switchBranch is the input a ComfySwitchNode passes on.
func (g *Graph) switchBranch(n *Node) string {
	if g.Bool(n, "switch", false) {
		return "on_true"
	}
	return "on_false"
}

// pipeFields are the parts of an Impact Pack basic pipe, in output order.
var pipeFields = []string{"model", "clip", "vae", "positive", "negative"}

// fromPipe follows a FromBasicPipe output to the ToBasicPipe input that
// filled it.
func (g *Graph) fromPipe(n *Node, slot int) (Link, bool) {
	pipe, _ := n.Inputs["basic_pipe"].(Link)
	if n.Type == "FromBasicPipe_v2" {
		if slot == 0 {
			return pipe, pipe.From != ""
		}
		slot--
	}
	src, _ := g.Source(pipe)
	if src == nil || src.Type != "ToBasicPipe" || slot >= len(pipeFields) {
		return Link{}, false
	}
	l, ok := src.Inputs[pipeFields[slot]].(Link)
	return l, ok
}
