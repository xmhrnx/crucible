package manifest

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Download is where a component's file can be fetched from. Written as a
// plain URL string when nothing else is set.
type Download struct {
	URL string `json:"url"`
	// SHA256 is checked after the download; Hugging Face shows it on a
	// file's page.
	SHA256 string `json:"sha256,omitempty"`
	// Size in bytes, for progress, disk space and memory estimates before
	// the file is here.
	Size int64 `json:"size,omitempty"`
	// File names the downloaded file; default: the URL's last segment.
	File string `json:"file,omitempty"`
}

// MarshalJSON writes a bare URL when only the URL is set.
func (d Download) MarshalJSON() ([]byte, error) {
	if d.SHA256 == "" && d.Size == 0 && d.File == "" {
		return json.Marshal(d.URL)
	}
	type plain Download
	return json.Marshal(plain(d))
}

// UnmarshalJSON accepts a URL string or {url, sha256, size, file}.
func (d *Download) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*d = Download{URL: s}
		return nil
	}
	type plain Download
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = Download(p)
	return nil
}

// FileName is the name the file is saved under.
func (d *Download) FileName() string {
	if d.File != "" {
		return d.File
	}
	u, err := url.Parse(d.URL)
	if err != nil {
		return ""
	}
	name, _ := url.PathUnescape(path.Base(u.Path))
	if name == "." || name == "/" {
		return ""
	}
	return name
}

// Variant replaces a component's file on one accelerator: a manifest can
// name a GGUF for Metal and an INT8 file for CUDA, say.
type Variant struct {
	Path     PathSpec  `json:"path,omitzero"`
	Download *Download `json:"download,omitempty"`
	Notes    string    `json:"notes,omitempty"`
}

// Accelerators are the variant keys: the compute backend of the machine.
var Accelerators = []string{"cuda", "rocm", "vulkan", "metal", "cpu"}

// Env is the machine manifests resolve for: which variant applies and
// where downloads without a path go.
type Env struct {
	Accelerator string
	ModelsDir   string
}

var (
	envMu sync.RWMutex
	env   Env
)

// SetEnv sets the machine manifests resolve for.
func SetEnv(e Env) {
	envMu.Lock()
	env = e
	envMu.Unlock()
}

// CurrentEnv is the machine manifests resolve for.
func CurrentEnv() Env {
	envMu.RLock()
	defer envMu.RUnlock()
	return env
}

// roleDirs are the models-folder subfolders downloads go to, ComfyUI's
// layout, so a models folder can be shared with it.
var roleDirs = map[string]string{
	"model": "checkpoints", "diffusion_model": "diffusion_models", "vae": "vae", "audio_vae": "vae",
	"preview_decoder": "vae_approx", "clip_vision": "clip_vision", "upscaler": "upscale_models",
}

// DownloadPath is where a download without a path is saved: the models
// folder, in the role's subfolder.
func DownloadPath(role string, d *Download) string {
	sub, ok := roleDirs[role]
	switch {
	case strings.HasPrefix(role, "lora:"):
		sub = "loras"
	case strings.HasPrefix(role, "detector:"):
		sub = filepath.Join("ultralytics", "bbox")
	case !ok:
		sub = "text_encoders"
	}
	return filepath.Join(CurrentEnv().ModelsDir, sub, d.FileName())
}

// pick applies the variant for the current accelerator, then fills an
// empty path from the download.
func pick(role string, p PathSpec, d *Download, variants map[string]*Variant) (PathSpec, *Download, string) {
	key := ""
	if v := variants[CurrentEnv().Accelerator]; v != nil && (!v.Path.IsEmpty() || v.Download != nil) {
		p, d, key = v.Path, v.Download, CurrentEnv().Accelerator
	}
	if p.IsEmpty() && d != nil && d.FileName() != "" {
		p = File(DownloadPath(role, d))
	}
	return p, d, key
}

var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// checkDownload validates one download entry.
func checkDownload(is *Issues, ptr string, d *Download, p PathSpec) {
	if d == nil {
		return
	}
	u, err := url.Parse(d.URL)
	switch {
	case err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "":
		is.add(Error, ptr+"/download", "download needs an http(s) URL, got %q", d.URL)
	case d.FileName() == "":
		is.add(Error, ptr+"/download", "can't tell the file name from %q; set download.file", d.URL)
	}
	if d.SHA256 != "" && !sha256Re.MatchString(d.SHA256) {
		is.add(Error, ptr+"/download/sha256", "sha256 must be 64 lowercase hex digits")
	}
	if d.Size < 0 {
		is.add(Error, ptr+"/download/size", "size can't be negative")
	}
	if p.IsDir() || len(p.Files) > 1 {
		is.add(Error, ptr+"/download", "a download is one file; the path is a folder or shards")
	}
}

// checkFileRefs checks each component's path/download/variants.
func checkFileRefs(is *Issues, ptr string, p PathSpec, d *Download, variants map[string]*Variant) {
	if p.IsEmpty() && d == nil && len(variants) == 0 {
		is.add(Error, ptr+"/path", "needs a path or a download")
	}
	checkDownload(is, ptr, d, p)
	for k, v := range variants {
		vp := fmt.Sprintf("%s/variants/%s", ptr, k)
		if !containsStr(Accelerators, k) {
			is.add(Error, vp, "unknown accelerator %q; valid: %s", k, strings.Join(Accelerators, ", "))
		}
		if v == nil || (v.Path.IsEmpty() && v.Download == nil) {
			is.add(Error, vp, "a variant needs a path or a download")
			continue
		}
		checkDownload(is, vp, v.Download, v.Path)
	}
	if p.IsEmpty() && d == nil && len(variants) > 0 {
		if _, ok := variants[CurrentEnv().Accelerator]; !ok && CurrentEnv().Accelerator != "" {
			is.add(Error, ptr+"/variants", "no file for this machine (%s); add a path, a download or a %q variant", CurrentEnv().Accelerator, CurrentEnv().Accelerator)
		}
	}
}

// FilePath is the LoRA's file: its path, or where its download goes.
func (l LoRA) FilePath() string {
	if l.Path == "" && l.Download != nil {
		return DownloadPath("lora:"+l.ID, l.Download)
	}
	return l.Path
}
