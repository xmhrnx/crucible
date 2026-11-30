package manifest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

var driveLetter = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// ResolvePath turns a manifest path string into an absolute path. It
// accepts / and \ as separators everywhere, drive letters, ~/ for the home
// folder, and paths relative to base (the manifest's folder).
func ResolvePath(base, p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}
	if driveLetter.MatchString(p) {
		if runtime.GOOS == "windows" {
			return filepath.Clean(strings.ReplaceAll(p, "/", `\`))
		}
		return strings.ReplaceAll(p, `\`, "/")
	}
	p = filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}

// Expand returns the files a PathSpec resolves to, in load order.
func (p PathSpec) Expand(base string) ([]string, error) {
	if !p.IsDir() {
		out := make([]string, 0, len(p.Files))
		for _, f := range p.Files {
			out = append(out, ResolvePath(base, f))
		}
		return out, nil
	}
	dir := ResolvePath(base, p.Dir)
	var out []string
	if !p.Recursive {
		matches, err := filepath.Glob(filepath.Join(dir, p.glob()))
		if err != nil {
			return nil, err
		}
		sort.Strings(matches)
		return matches, nil
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ok, _ := filepath.Match(p.glob(), d.Name()); ok && !d.IsDir() {
			out = append(out, path)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// Relativize rewrites an absolute path relative to root when it's inside
// it, using forward slashes so the manifest works on every platform.
func Relativize(root, abs string) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(abs)
	}
	return "./" + filepath.ToSlash(rel)
}
