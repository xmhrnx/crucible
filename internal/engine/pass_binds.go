package engine

import (
	"strconv"
	"strings"
)

// Pass settings are bound as "stages.<n>.<field>" and
// "detailers.<n>.<field>", n counting from 0 in the manifest's list.
var passFields = map[string]map[string]BindInfo{
	"stages": {
		"until_step":    {Types: []string{"int"}, Help: "Last step of this stage."},
		"cfg_scale":     {Types: []string{"float"}, Help: "CFG of this stage."},
		"sample_method": {Types: []string{"enum"}, Help: "Sampler of this stage."},
	},
	"detailers": {
		"enabled":         {Types: []string{"bool"}, Help: "Run this detail pass."},
		"prompt":          {Types: []string{"text"}, Help: "Prompt for the detected areas; empty uses the main prompt."},
		"negative_prompt": {Types: []string{"text"}, Help: "Negative prompt for the detected areas."},
		"strength":        {Types: []string{"float"}, Help: "How much of each area is repainted."},
		"steps":           {Types: []string{"int"}, Help: "Steps per area."},
		"cfg_scale":       {Types: []string{"float"}, Help: "CFG per area."},
		"sample_method":   {Types: []string{"enum"}, Help: "Sampler per area."},
		"scheduler":       {Types: []string{"enum"}, Help: "Scheduler per area."},
		"confidence":      {Types: []string{"float"}, Help: "Minimum detection confidence."},
		"max_objects":     {Types: []string{"int"}, Help: "Most areas repainted."},
		"size":            {Types: []string{"int"}, Help: "Resolution each area is repainted at."},
		"padding":         {Types: []string{"int"}, Help: "Pixels of context around each area."},
		"dilate":          {Types: []string{"int"}, Help: "Pixels the mask grows by."},
		"blur":            {Types: []string{"float"}, Help: "Mask feathering."},
	},
}

// PassBind splits a pass bind target into its list, index and field.
func PassBind(name string) (list string, index int, field string, ok bool) {
	parts := strings.Split(name, ".")
	if len(parts) != 3 {
		return "", 0, "", false
	}
	fields, known := passFields[parts[0]]
	if !known {
		return "", 0, "", false
	}
	i, err := strconv.Atoi(parts[1])
	if err != nil || i < 0 || strconv.Itoa(i) != parts[1] {
		return "", 0, "", false
	}
	if _, known := fields[parts[2]]; !known {
		return "", 0, "", false
	}
	return parts[0], i, parts[2], true
}

func lookupPassBind(name string) (BindInfo, bool) {
	list, _, field, ok := PassBind(name)
	if !ok {
		return BindInfo{}, false
	}
	info := passFields[list][field]
	info.Name = name
	return info, true
}
