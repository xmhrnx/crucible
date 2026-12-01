package comfy

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// subgraphInput is the proxy node standing for a subgraph's inputs inside
// one of its instances.
const subgraphInput = "#subgraph-input"

// Parse reads workflow JSON in either ComfyUI format: the editor's
// workflow ({"nodes": …, "links": …}) or the API prompt
// ({"<id>": {"class_type": …, "inputs": …}}).
func Parse(data []byte) (*Graph, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("not a ComfyUI workflow: %w", err)
	}
	if _, ok := probe["nodes"]; ok {
		return parseUI(data)
	}
	if _, ok := probe["schema_version"]; ok {
		return nil, errors.New("this is a Crucible manifest, not a ComfyUI workflow")
	}
	return parseAPI(probe)
}

// --- API prompt format ---

func parseAPI(raw map[string]json.RawMessage) (*Graph, error) {
	g := &Graph{Nodes: map[string]*Node{}}
	for id, msg := range raw {
		var n struct {
			ClassType string                     `json:"class_type"`
			Inputs    map[string]json.RawMessage `json:"inputs"`
			Meta      struct {
				Title string `json:"title"`
			} `json:"_meta"`
		}
		if json.Unmarshal(msg, &n) != nil || n.ClassType == "" {
			continue
		}
		node := &Node{ID: id, Type: n.ClassType, Title: n.Meta.Title, Inputs: map[string]any{}}
		for k, v := range n.Inputs {
			node.Inputs[k] = apiValue(v)
		}
		g.Nodes[id] = node
	}
	if len(g.Nodes) == 0 {
		return nil, errors.New("no ComfyUI nodes in the file")
	}
	return g, nil
}

// apiValue reads an API input: ["<node id>", slot] is a link.
func apiValue(raw json.RawMessage) any {
	var pair []any
	if json.Unmarshal(raw, &pair) == nil && len(pair) == 2 {
		if id, ok := pair[0].(string); ok {
			if slot, ok := pair[1].(float64); ok {
				return Link{From: id, Slot: int(slot)}
			}
		}
	}
	var v any
	_ = json.Unmarshal(raw, &v)
	return v
}

// --- editor workflow format ---

type uiInput struct {
	Name   string                 `json:"name"`
	Label  string                 `json:"label"`
	Type   any                    `json:"type"`
	Link   *int                   `json:"link"`
	Widget *struct{ Name string } `json:"widget"`
}

type uiNode struct {
	ID      json.RawMessage `json:"id"`
	Type    string          `json:"type"`
	Title   string          `json:"title"`
	Mode    int             `json:"mode"`
	Inputs  []uiInput       `json:"inputs"`
	Outputs []struct {
		Type any `json:"type"`
	} `json:"outputs"`
	WidgetsValues json.RawMessage `json:"widgets_values"`
	Properties    struct {
		// ProxyWidgets name the inner [node id, widget] each of a subgraph
		// instance's widget values belongs to.
		ProxyWidgets [][]any `json:"proxyWidgets"`
	} `json:"properties"`
}

type uiLink struct {
	ID         int
	OriginID   string
	OriginSlot int
	TargetID   string
	TargetSlot int
}

type uiSubgraph struct {
	ID     string            `json:"id"`
	Nodes  []uiNode          `json:"nodes"`
	Links  []json.RawMessage `json:"links"`
	Inputs []struct {
		Name  string `json:"name"`
		Label string `json:"label"`
	} `json:"inputs"`
}

type uiWorkflow struct {
	Nodes       []uiNode          `json:"nodes"`
	Links       []json.RawMessage `json:"links"`
	Definitions struct {
		Subgraphs []uiSubgraph `json:"subgraphs"`
	} `json:"definitions"`
	Extra struct {
		// GroupNodes are the editor's older node groups, used as
		// "workflow>Name" (or "workflow/Name") node types.
		GroupNodes map[string]uiGroup `json:"groupNodes"`
	} `json:"extra"`
}

type uiGroup struct {
	Nodes []struct {
		Index         int             `json:"index"`
		Type          string          `json:"type"`
		Inputs        []uiInput       `json:"inputs"`
		WidgetsValues json.RawMessage `json:"widgets_values"`
		Outputs       []struct {
			Type any `json:"type"`
		} `json:"outputs"`
	} `json:"nodes"`
	Links [][]any `json:"links"`
}

// uiDefs are the reusable definitions a workflow's nodes refer to.
type uiDefs struct {
	subs   map[string]uiSubgraph
	groups map[string]uiGroup
}

func parseUI(data []byte) (*Graph, error) {
	var wf uiWorkflow
	if err := json.Unmarshal(data, &wf); err != nil {
		return nil, fmt.Errorf("reading the workflow: %w", err)
	}
	defs := uiDefs{subs: map[string]uiSubgraph{}, groups: wf.Extra.GroupNodes}
	for _, s := range wf.Definitions.Subgraphs {
		defs.subs[s.ID] = s
	}
	g := &Graph{Nodes: map[string]*Node{}}
	if err := addUINodes(g, "", wf.Nodes, wf.Links, defs, 0, nil); err != nil {
		return nil, err
	}
	if len(g.Nodes) == 0 {
		return nil, errors.New("no ComfyUI nodes in the file")
	}
	return g, nil
}

// addUINodes adds one level of nodes; ids get the prefix of the subgraph
// instances they're inside, and proxy is that instance's input node.
func addUINodes(g *Graph, prefix string, nodes []uiNode, rawLinks []json.RawMessage, defs uiDefs, depth int, proxy *Node) error {
	if depth > 16 {
		return errors.New("subgraphs are nested too deeply")
	}
	links := map[int]uiLink{}
	for _, raw := range rawLinks {
		if l, ok := readLink(raw); ok {
			links[l.ID] = l
		}
	}
	id := func(raw string) string {
		switch raw {
		case "-10":
			return prefix + subgraphInput
		case "-20":
			return ""
		}
		return prefix + raw
	}
	for _, un := range nodes {
		if un.Mode == 2 { // muted: never runs
			continue
		}
		n := &Node{ID: prefix + rawID(un.ID), Type: un.Type, Title: un.Title, Inputs: map[string]any{}, Bypassed: un.Mode == 4}
		for _, o := range un.Outputs {
			n.outputTypes = append(n.outputTypes, fmt.Sprint(o.Type))
		}
		for _, in := range un.Inputs {
			n.inputOrder = append(n.inputOrder, in.Name)
			n.inputTypes = append(n.inputTypes, fmt.Sprint(in.Type))
		}
		s, isSub := defs.subs[un.Type]
		group, isGroup := defs.group(un.Type)
		if !isSub && !isGroup {
			setWidgets(n, un)
		}
		var given []any // a subgraph instance's linked inputs
		for _, in := range un.Inputs {
			var v any
			if in.Link != nil {
				if l, ok := links[*in.Link]; ok && id(l.OriginID) != "" {
					if l.OriginID == "-10" && !proxy.supplies(l.OriginSlot) {
						// From the enclosing subgraph's inputs, which the
						// instance leaves to this node's own widget.
						given = append(given, nil)
						continue
					}
					v = Link{From: id(l.OriginID), Slot: l.OriginSlot}
					n.Inputs[in.Name] = v
				}
			}
			given = append(given, v)
		}
		g.Nodes[n.ID] = n
		if isSub {
			if err := addSubgraph(g, n, un, given, s, defs, depth); err != nil {
				return err
			}
		}
		if isGroup {
			addGroup(g, n, un, group)
		}
	}
	return nil
}

// addSubgraph adds a subgraph instance's inner nodes. Its inputs become a
// proxy node the inner links read from; its outputs map to the inner
// nodes that produce them.
func addSubgraph(g *Graph, inst *Node, un uiNode, given []any, s uiSubgraph, defs uiDefs, depth int) error {
	prefix := inst.ID + ":"
	proxy := &Node{ID: prefix + subgraphInput, Type: subgraphInput, Inputs: map[string]any{}}
	used := make([]bool, len(un.Inputs))
	for i, in := range s.Inputs {
		key := "in" + strconv.Itoa(i)
		proxy.inputOrder = append(proxy.inputOrder, key)
		for j, x := range un.Inputs {
			if !used[j] && x.Name == in.Name && x.Label == in.Label {
				used[j] = true
				if j < len(given) && given[j] != nil {
					proxy.Inputs[key] = given[j]
				}
				break
			}
		}
	}
	g.Nodes[proxy.ID] = proxy
	inst.subOut = map[int]Link{}
	for _, raw := range s.Links {
		l, ok := readLink(raw)
		if ok && l.TargetID == "-20" {
			from := prefix + l.OriginID
			if l.OriginID == "-10" {
				from = proxy.ID
			}
			inst.subOut[l.TargetSlot] = Link{From: from, Slot: l.OriginSlot}
		}
	}
	if err := addUINodes(g, prefix, s.Nodes, s.Links, defs, depth+1, proxy); err != nil {
		return err
	}
	// The instance's own widget values override the inner widgets they
	// were promoted from, unless something is linked there.
	values := widgetList(un.WidgetsValues)
	for i, pw := range un.Properties.ProxyWidgets {
		if i >= len(values) || len(pw) != 2 {
			continue
		}
		inner := g.Nodes[prefix+fmt.Sprint(pw[0])]
		name, _ := pw[1].(string)
		if inner == nil || name == "" || name == "control_after_generate" {
			continue
		}
		if l, linked := inner.Inputs[name].(Link); linked && l.From != proxy.ID {
			continue
		}
		inner.Inputs[name] = values[i]
	}
	return nil
}

// supplies reports whether a subgraph instance gives its input slot a
// link or a value.
func (proxy *Node) supplies(slot int) bool {
	return proxy != nil && slot < len(proxy.inputOrder) && proxy.Inputs[proxy.inputOrder[slot]] != nil
}

func widgetList(raw json.RawMessage) []any {
	var values []any
	_ = json.Unmarshal(raw, &values)
	return values
}

func rawID(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return strconv.FormatInt(int64(f), 10)
	}
	return string(raw)
}

// readLink reads a link as [id, origin, slot, target, slot, type] or as
// the object form subgraphs use.
func readLink(raw json.RawMessage) (uiLink, bool) {
	var arr []any
	if json.Unmarshal(raw, &arr) == nil && len(arr) >= 5 {
		num := func(v any) (int, bool) { f, ok := v.(float64); return int(f), ok }
		str := func(v any) string {
			if f, ok := v.(float64); ok {
				return strconv.FormatInt(int64(f), 10)
			}
			return fmt.Sprint(v)
		}
		id, ok1 := num(arr[0])
		os, ok2 := num(arr[2])
		ts, ok3 := num(arr[4])
		return uiLink{ID: id, OriginID: str(arr[1]), OriginSlot: os, TargetID: str(arr[3]), TargetSlot: ts}, ok1 && ok2 && ok3
	}
	var obj struct {
		ID         int             `json:"id"`
		OriginID   json.RawMessage `json:"origin_id"`
		OriginSlot int             `json:"origin_slot"`
		TargetID   json.RawMessage `json:"target_id"`
		TargetSlot int             `json:"target_slot"`
	}
	if json.Unmarshal(raw, &obj) != nil || obj.OriginID == nil {
		return uiLink{}, false
	}
	return uiLink{ID: obj.ID, OriginID: rawID(obj.OriginID), OriginSlot: obj.OriginSlot, TargetID: rawID(obj.TargetID), TargetSlot: obj.TargetSlot}, true
}

// setWidgets names a node's widget values: from the table of known nodes,
// else from the widget inputs the editor lists.
func setWidgets(n *Node, un uiNode) {
	var dict map[string]any
	if json.Unmarshal(un.WidgetsValues, &dict) == nil {
		for k, v := range dict {
			n.Inputs[k] = v
		}
		return
	}
	var values []any
	if json.Unmarshal(un.WidgetsValues, &values) != nil {
		return
	}
	names, known := widgetNames[un.Type]
	if !known {
		for _, in := range un.Inputs {
			if in.Widget != nil {
				names = append(names, in.Widget.Name)
			}
		}
	}
	if isPrimitive(un.Type) {
		names = []string{"value"}
	}
	if un.Type == "Power Lora Loader (rgthree)" {
		powerLoras(n, values)
		return
	}
	vi := 0
	for _, name := range names {
		if vi >= len(values) {
			break
		}
		n.Inputs[name] = values[vi]
		vi++
		if seedWidget(name) && vi < len(values) && isControl(values[vi]) {
			vi++
		}
	}
}

func seedWidget(name string) bool {
	return name == "seed" || name == "noise_seed" || name == "value"
}

// isControl reports the editor's "control after generate" value that
// follows a seed: a mode name, or a boolean in older workflows.
func isControl(v any) bool {
	switch x := v.(type) {
	case bool:
		return true
	case string:
		return x == "fixed" || x == "increment" || x == "decrement" || x == "randomize"
	}
	return false
}

// powerLoras reads rgthree's Power Lora Loader rows as lora_1, lora_2, …
// inputs holding {on, lora, strength, strengthTwo}.
func powerLoras(n *Node, values []any) {
	k := 0
	for _, v := range values {
		row, ok := v.(map[string]any)
		if !ok || row["lora"] == nil {
			continue
		}
		k++
		n.Inputs["lora_"+strconv.Itoa(k)] = row
	}
}

func sortNodes(ns []*Node) {
	sort.Slice(ns, func(i, j int) bool {
		a, b := ns[i].ID, ns[j].ID
		if len(a) != len(b) && !strings.Contains(a+b, ":") {
			return len(a) < len(b)
		}
		return a < b
	})
}

// group finds a group node's definition by its node type.
func (d uiDefs) group(typ string) (uiGroup, bool) {
	for _, sep := range []string{"workflow>", "workflow/"} {
		if name, ok := strings.CutPrefix(typ, sep); ok {
			gr, found := d.groups[name]
			return gr, found
		}
	}
	return uiGroup{}, false
}

// addGroup adds an older group node's inner nodes. The instance's widget
// values are the inner nodes' in order; inner inputs not linked inside
// the group are the instance's inputs, and inner outputs not used inside
// are its outputs, both in node order.
func addGroup(g *Graph, inst *Node, un uiNode, gr uiGroup) {
	prefix := inst.ID + ":"
	values := widgetList(un.WidgetsValues)
	vi := 0
	linkedIn := map[[2]int]bool{}
	usedOut := map[[2]int]bool{}
	for _, l := range gr.Links {
		if len(l) >= 4 {
			o, os, t, ts := num(l[0], -1), num(l[1], -1), num(l[2], -1), num(l[3], -1)
			linkedIn[[2]int{int(t), int(ts)}] = true
			usedOut[[2]int{int(o), int(os)}] = true
		}
	}
	nodes := map[int]*Node{}
	extIn := 0
	inst.subOut = map[int]Link{}
	out := 0
	for _, gn := range gr.Nodes {
		n := &Node{ID: prefix + strconv.Itoa(gn.Index), Type: gn.Type, Inputs: map[string]any{}}
		own := widgetList(gn.WidgetsValues)
		take := len(own)
		if take == 0 {
			take = len(widgetNames[gn.Type])
		}
		mine := make([]any, 0, take)
		for k := 0; k < take; k++ {
			switch {
			case vi < len(values):
				mine = append(mine, values[vi])
				vi++
			case k < len(own):
				mine = append(mine, own[k])
			}
		}
		raw, _ := json.Marshal(mine)
		setWidgets(n, uiNode{Type: gn.Type, Inputs: gn.Inputs, WidgetsValues: raw})
		for slot, in := range gn.Inputs {
			n.inputOrder = append(n.inputOrder, in.Name)
			n.inputTypes = append(n.inputTypes, fmt.Sprint(in.Type))
			if linkedIn[[2]int{gn.Index, slot}] || in.Widget != nil {
				continue
			}
			if extIn < len(un.Inputs) {
				if v, ok := inst.Inputs[un.Inputs[extIn].Name]; ok {
					n.Inputs[in.Name] = v
				}
			}
			extIn++
		}
		for slot, o := range gn.Outputs {
			n.outputTypes = append(n.outputTypes, fmt.Sprint(o.Type))
			if !usedOut[[2]int{gn.Index, slot}] {
				inst.subOut[out] = Link{From: n.ID, Slot: slot}
				out++
			}
		}
		nodes[gn.Index] = n
		g.Nodes[n.ID] = n
	}
	for _, l := range gr.Links {
		if len(l) < 4 {
			continue
		}
		o, os, t, ts := int(num(l[0], -1)), int(num(l[1], -1)), int(num(l[2], -1)), int(num(l[3], -1))
		if target := nodes[t]; target != nil && nodes[o] != nil && ts < len(target.inputOrder) {
			target.Inputs[target.inputOrder[ts]] = Link{From: nodes[o].ID, Slot: os}
		}
	}
}
