package editor

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
	"crucible/internal/ui/components"
	"crucible/internal/ui/screens/editor/props"
	"crucible/internal/ui/theme"
)

// outputSection edits where results go and how they're named.
func outputSection(d *Draft) giode.Element {
	out := func() *manifest.Output {
		if d.M.Output == nil {
			d.M.Output = &manifest.Output{}
		}
		return d.M.Output
	}
	tidy := func() {
		if o := d.M.Output; o != nil && o.Folder == "" && o.FilenameTemplate == "" {
			d.M.Output = nil
		}
		d.Changed()
	}
	get := func() manifest.Output {
		if d.M.Output == nil {
			return manifest.Output{}
		}
		return *d.M.Output
	}
	return components.Section("Output", nil,
		props.Mono(d.Key("/output/folder"), "Folder", "the app's output folder", d.Issues.At("/output/folder"),
			func() string { return get().Folder }, func(v string) { out().Folder = v; tidy() }),
		props.Mono(d.Key("/output/filename_template"), "File name", manifest.DefaultFilenameTemplate, d.Issues.At("/output/filename_template"),
			func() string { return get().FilenameTemplate }, func(v string) { out().FilenameTemplate = v; tidy() }),
		giode.Text("Tokens: {date} {time} {manifest} {input_name} {seed} {index} {job}", theme.Caption()),
	)
}
