package editor

import (
	"strconv"
	"strings"
)

const (
	general = iota
	files
	loras
	engineOptions
	inputs
	fixed
	presets
	output
)

var sectionLabels = []string{
	general:       "General",
	files:         "Files",
	loras:         "LoRAs",
	engineOptions: "Engine",
	inputs:        "Inputs",
	fixed:         "Fixed",
	presets:       "Presets",
	output:        "Output",
}

// issueSection maps a JSON pointer to its form section. Settings without
// a form field are editable in the JSON view.
func issueSection(path string) (int, bool) {
	root, rest, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch root {
	case "id", "name", "description", "architecture", "backend", "tasks":
		return general, true
	case "components":
		key, _, _ := strings.Cut(rest, "/")
		if key == "loras" {
			return loras, true
		}
		return files, true
	case "engine_options":
		return engineOptions, true
	case "inputs":
		return inputs, true
	case "fixed":
		return fixed, true
	case "presets":
		return presets, true
	case "output":
		return output, true
	default:
		return 0, false
	}
}

func (sc *Screen) showIssue(path string) {
	d := sc.cur
	section, ok := issueSection(path)
	if !ok || d.M == nil || d.ParseErr != nil {
		sc.tabs.SetSelected(jsonView)
		return
	}
	if section == inputs {
		index, _, _ := strings.Cut(strings.TrimPrefix(path, "/inputs/"), "/")
		if i, err := strconv.Atoi(index); err == nil && i >= 0 && i < len(d.M.Inputs) {
			d.openInputs()[i] = true
		}
	}
	d.section = section
	sc.tabs.SetSelected(formView)
}
