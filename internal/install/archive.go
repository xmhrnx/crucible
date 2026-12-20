package install

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// entryPath maps an archive entry to where it goes under dest: strip
// drops leading folders, flat drops all folders. "" skips the entry.
func entryPath(dest, name string, strip int, flat bool) (string, error) {
	name = strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, `\`, "/")), "/")
	parts := strings.Split(name, "/")
	if len(parts) <= strip || name == "" {
		return "", nil
	}
	rel := strings.Join(parts[strip:], "/")
	if flat {
		rel = parts[len(parts)-1]
	}
	out := filepath.Join(dest, filepath.FromSlash(rel))
	if !strings.HasPrefix(out, filepath.Clean(dest)+string(filepath.Separator)) {
		return "", fmt.Errorf("archive entry %q leaves the destination", name)
	}
	return out, nil
}

// unzip extracts the zip's files that keep accepts (all when nil) into
// dest. Symbolic links are recreated outside Windows.
func unzip(src, dest string, strip int, flat bool, keep func(name string) bool) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if f.FileInfo().IsDir() || (keep != nil && !keep(f.Name)) {
			continue
		}
		out, err := entryPath(dest, f.Name, strip, flat)
		if err != nil || out == "" {
			if err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 && runtime.GOOS != "windows" {
			target, err := io.ReadAll(io.LimitReader(rc, 4096))
			rc.Close()
			if err != nil {
				return err
			}
			if len(target) >= 4096 || !filepath.IsLocal(string(target)) || flat && filepath.Base(string(target)) != string(target) {
				return fmt.Errorf("unexpected archive link %q", f.Name)
			}
			os.Remove(out)
			if err := os.Symlink(string(target), out); err != nil {
				return err
			}
			continue
		}
		err = writeFile(out, rc, f.Mode().Perm()|0o600)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// untarGz extracts a .tar.gz into dest.
func untarGz(src, dest string, strip int) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		out, err := entryPath(dest, h.Name, strip, false)
		if err != nil {
			return err
		}
		if out == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := writeFile(out, tr, os.FileMode(h.Mode).Perm()|0o600); err != nil { //nolint:gosec // G115: Perm keeps the low 9 bits
			return err
		}
	}
}

func writeFile(path string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
