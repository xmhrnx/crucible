package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"crucible/internal/comfy"
	"crucible/internal/manifest"
	"crucible/internal/settings"
)

type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

// importComfy converts a ComfyUI workflow (JSON or PNG) into a manifest.
func importComfy(args []string) int {
	fs := flag.NewFlagSet("import-comfy", flag.ContinueOnError)
	out := fs.String("out", "", "manifest file to write (default: <workflow name>.json here)")
	torch := fs.Bool("torch", false, "use the PyTorch backend, keeping ComfyUI's sampler names")
	var models stringList
	fs.Var(&models, "models", "models folder in ComfyUI's layout to find files in (repeatable; default: the app's)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: app import-comfy [--out m.json] [--models dir]... [--torch] <workflow.json|.png>")
		return 2
	}
	src := fs.Arg(0)
	if len(models) == 0 {
		if cfg, err := settings.Load(); err == nil && cfg.ModelsFolder != "" {
			models = append(models, cfg.ModelsFolder)
		}
	}
	g, err := comfy.Load(src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "import-comfy:", err)
		return 1
	}
	opt := comfy.Options{Name: strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)), ModelsDirs: models}
	if *torch {
		opt.Backend = "torch"
	}
	r, err := comfy.Convert(g, opt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "import-comfy:", err)
		return 1
	}
	dest := *out
	if dest == "" {
		dest = r.Manifest.ID + ".json"
	}
	if _, err := manifest.Save(dest, r.Manifest); err != nil {
		fmt.Fprintln(os.Stderr, "import-comfy:", err)
		return 1
	}
	fmt.Println(dest)
	for _, m := range r.Missing {
		fmt.Fprintln(os.Stderr, "not found:", m)
	}
	for _, n := range r.Notes {
		fmt.Fprintln(os.Stderr, "note:", n)
	}
	return 0
}
