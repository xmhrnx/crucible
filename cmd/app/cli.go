package main

import (
	"fmt"
	"os"

	"crucible/internal/manifest"
)

// The signed macOS build supplies a dedicated native library host.
var launchWorker = runWorker

// cli runs a subcommand; handled is false when the arguments are for the UI.
func cli(args []string) (code int, handled bool) {
	switch args[0] {
	case "--worker":
		return launchWorker(args[1:]), true
	case "validate":
		return validate(args[1:]), true
	case "run":
		return runJob(args[1:]), true
	case "bench":
		return bench(args[1:]), true
	case "fix-gguf":
		return fixGGUF(args[1:]), true
	case "import-comfy":
		return importComfy(args[1:]), true
	case "-h", "--help", "help":
		//nolint:dupword // one command per line, so "app" repeats
		fmt.Println(`usage:
  app                                   open the app
  app validate <manifest.json>...       validate manifests and their files
  app run --manifest m.json --job job.json [--input dir]
  app bench --manifest m.json --job job.json [--runs 3]
  app fix-gguf <in.gguf> [out.gguf]     convert a ComfyUI-GGUF file for stable-diffusion.cpp
  app import-comfy <workflow.json|.png> [--out m.json] [--models dir]... [--torch]
                                        make a manifest from a ComfyUI workflow`)
		return 0, true
	}
	return 0, false
}

func validate(paths []string) int {
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "usage: app validate <manifest.json>...")
		return 2
	}
	code := 0
	for _, p := range paths {
		doc, err := manifest.Load(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p, err)
			code = 1
			continue
		}
		issues := manifest.Validate(doc, true)
		if len(issues) == 0 {
			fmt.Printf("%s: ok\n", p)
			continue
		}
		for _, is := range issues.Sorted() {
			fmt.Printf("%s: %s\n", p, is)
		}
		if issues.HasErrors() {
			code = 1
		}
	}
	return code
}
