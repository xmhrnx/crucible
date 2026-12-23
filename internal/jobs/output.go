package jobs

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crucible/internal/manifest"
	"crucible/internal/pngmeta"
)

// OutputPath expands a manifest's filename template for one output and
// returns a path that doesn't exist yet.
func OutputPath(defaultFolder string, j *Job, out Output, now time.Time) string {
	return unique(filepath.Join(OutputFolder(defaultFolder, j.Manifest), outputName(j, out, now)))
}

// OutputPathIn names an output in dir (an input image's folder), without
// the folders of the filename template.
func OutputPathIn(dir string, j *Job, out Output, now time.Time) string {
	return unique(filepath.Join(dir, filepath.Base(outputName(j, out, now))))
}

// outputName expands the manifest's filename template.
func outputName(j *Job, out Output, now time.Time) string {
	tmpl := manifest.DefaultFilenameTemplate
	if o := j.Manifest.Output; o != nil {
		if o.FilenameTemplate != "" {
			tmpl = o.FilenameTemplate
		}
	}
	r := strings.NewReplacer(
		"{date}", now.Format("2006-01-02"),
		"{time}", now.Format("150405"),
		"{manifest}", safe(j.Manifest.ID),
		"{input_name}", safe(j.InputName),
		"{seed}", strconv.FormatInt(out.Seed, 10),
		"{index}", strconv.Itoa(out.Index),
		"{job}", j.ID,
	)
	name := filepath.FromSlash(r.Replace(tmpl))
	if j.Params.VideoFrames > 0 {
		ext := filepath.Ext(name)
		if strings.EqualFold(ext, ".png") || strings.EqualFold(ext, ".mp4") {
			name = strings.TrimSuffix(name, ext)
		}
		return name + ".mp4"
	}
	if !strings.EqualFold(filepath.Ext(name), ".png") {
		name += ".png"
	}
	return name
}

// OutputFolder is where a manifest's outputs are saved (before any
// folders in its filename template).
func OutputFolder(defaultFolder string, m *manifest.Manifest) string {
	if m != nil && m.Output != nil && m.Output.Folder != "" {
		return manifest.ResolvePath(defaultFolder, m.Output.Folder)
	}
	return defaultFolder
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
}

func unique(path string) string {
	// Only a successful lookup establishes a collision. For access or path
	// errors let the write return the cause instead of looping forever.
	if _, err := os.Lstat(path); err != nil {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		p := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
}

// Finalize saves a worker output. PNGs also carry an embedded job record.
func Finalize(raw string, dest string, rec Record) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if rec.Params.VideoFrames > 0 {
		return saveVideo(raw, dest)
	}
	meta, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return saveOutput(raw, dest, func(out io.Writer, src io.Reader) error {
		return pngmeta.InsertTo(out, src, string(meta))
	})
}

// ReadRecord reads the job record from an output PNG.
func ReadRecord(path string) (Record, error) {
	text, err := pngmeta.ReadFile(path)
	if err != nil {
		return Record{}, err
	}
	var rec Record
	if err := json.Unmarshal([]byte(text), &rec); err != nil {
		return Record{}, fmt.Errorf("job metadata: %w", err)
	}
	return rec, nil
}

// saveVideo streams a completed MP4 to the output directory, which may
// live on a different volume. Leave the source available for a retry.
func saveVideo(raw, dest string) error {
	// Avoid copying large files on the UI thread when both directories
	// support hard links. Link also refuses to replace existing outputs.
	if err := os.Link(raw, dest); err == nil {
		return os.Remove(raw)
	}
	return saveOutput(raw, dest, func(out io.Writer, src io.Reader) error {
		_, err := io.Copy(out, src)
		return err
	})
}

// saveOutput never overwrites an existing file. On failure, discard only
// the partial destination and keep the worker output available for retry.
func saveOutput(raw, dest string, write func(io.Writer, io.Reader) error) error {
	src, err := os.Open(raw)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		src.Close()
		return err
	}
	err = write(out, src)
	src.Close()
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(dest)
		return err
	}
	return os.Remove(raw)
}
