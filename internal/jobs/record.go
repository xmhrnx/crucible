package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"crucible/internal/appinfo"
	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// AppVersion is written into every output.
var AppVersion = "0.1.0-dev"

// Record is the job metadata stored in each output PNG and in history.
type Record struct {
	App          string                     `json:"app"`
	AppVersion   string                     `json:"app_version"`
	Backend      string                     `json:"backend"`
	SDCppCommit  string                     `json:"sdcpp_commit,omitempty"`
	ManifestID   string                     `json:"manifest_id"`
	ManifestName string                     `json:"manifest_name"`
	ManifestPath string                     `json:"manifest_path"`
	Components   map[string]string          `json:"component_fingerprints"`
	Values       map[string]json.RawMessage `json:"values"`
	Params       engine.Params              `json:"params"`
	Seed         int64                      `json:"seed"`
	Index        int                        `json:"index"`
	InputName    string                     `json:"input_name"`
	Created      time.Time                  `json:"created"`
	DurationMs   int64                      `json:"duration_ms"`
}

// NewRecord builds the record for one output of a job.
func NewRecord(j *Job, out Output, backend, commit string) (Record, error) {
	vals := map[string]json.RawMessage{}
	for k, v := range j.Values {
		b, err := json.Marshal(v)
		if err != nil {
			return Record{}, err
		}
		vals[k] = b
	}
	p := j.Params
	p.Seed = out.Seed
	return Record{
		App: appinfo.ID, AppVersion: AppVersion, Backend: backend, SDCppCommit: commit,
		ManifestID: j.Manifest.ID, ManifestName: j.Manifest.Name, ManifestPath: j.ManifestPath,
		Components: Fingerprints(j.Manifest, j.Base()), Values: vals, Params: p,
		Seed: out.Seed, Index: out.Index, InputName: j.InputName,
		Created: time.Now(), DurationMs: j.Finished.Sub(j.Started).Milliseconds(),
	}, nil
}

var fpCache sync.Map // path|size|mtime → fingerprint

// Fingerprints hashes each component file. Model files are many GB, so the
// hash covers the size and the first and last MiB; it identifies a file,
// it doesn't verify it.
func Fingerprints(m *manifest.Manifest, base string) map[string]string {
	out := map[string]string{}
	for _, s := range manifest.Slots(m) {
		files, _ := s.Path.Expand(base)
		h := sha256.New()
		for _, f := range files {
			h.Write([]byte(fingerprint(f)))
		}
		if len(files) > 0 {
			out[s.Role] = hex.EncodeToString(h.Sum(nil))[:24]
		}
	}
	return out
}

func fingerprint(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "missing"
	}
	key := fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())
	if v, ok := fpCache.Load(key); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return "unreadable"
	}
	defer f.Close()
	h := sha256.New()
	_, _ = fmt.Fprint(h, st.Size()) // hash writes never fail
	const chunk = 1 << 20
	_, _ = io.CopyN(h, f, chunk)
	if st.Size() > 2*chunk {
		_, _ = f.Seek(-chunk, io.SeekEnd)
		_, _ = io.CopyN(h, f, chunk)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	fpCache.Store(key, sum)
	return sum
}
