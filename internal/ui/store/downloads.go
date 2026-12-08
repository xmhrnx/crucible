package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/securestore"

	"crucible/internal/download"
	"crucible/internal/library"
	"crucible/internal/manifest"
)

// hfTokenKey is the Hugging Face token's name in the credential store.
const hfTokenKey = "huggingface.token"

// MissingDownloads lists an entry's files that aren't on disk but have a
// download in the manifest.
func MissingDownloads(e *library.Entry) []download.Item {
	if e == nil || e.Doc.Manifest == nil {
		return nil
	}
	m := e.Doc.Manifest
	base := filepath.Dir(e.Doc.Path)
	var out []download.Item
	for _, s := range manifest.Slots(m) {
		if s.Download == nil {
			continue
		}
		files, err := s.Path.Expand(base)
		if err != nil || len(files) != 1 {
			continue
		}
		if _, err := os.Stat(files[0]); err == nil {
			continue
		}
		role := strings.TrimPrefix(s.Role, "lora:")
		out = append(out, download.Item{URL: s.Download.URL, Dest: files[0], SHA256: s.Download.SHA256,
			Size: s.Download.Size, Label: m.Name + " · " + role})
	}
	return out
}

// DownloadMissing queues an entry's missing files.
func (s *Store) DownloadMissing(e *library.Entry) {
	items := MissingDownloads(e)
	if len(items) == 0 {
		return
	}
	s.Downloads.Add(items...)
}

// DownloadsFor are the download tasks for an entry's missing files.
func (s *Store) DownloadsFor(items []download.Item) []*download.Task {
	var out []*download.Task
	for _, it := range items {
		if t := s.Downloads.Find(it.Dest); t != nil {
			out = append(out, t)
		}
	}
	return out
}

// downloadFinished re-checks the manifests that use a finished file.
func (s *Store) downloadFinished(t *download.Task) {
	if t.State == download.Failed {
		s.Toast(giode.ToastError, "Download of %s failed: %v", filepath.Base(t.Dest), t.Err)
		return
	}
	for _, e := range s.Entries {
		for _, it := range MissingDownloads(e) {
			if it.Dest == t.Dest {
				s.RefreshEntry(e.Doc.Path)
			}
		}
		if e.Issues.HasErrors() {
			s.RefreshEntry(e.Doc.Path)
		}
	}
	if s.Downloads.Running() == 0 {
		s.Toast(giode.ToastSuccess, "Downloads finished")
	}
}

// LoadHFToken reads the Hugging Face token from the credential store, off
// the UI goroutine (a keyring may ask to be unlocked).
func (s *Store) LoadHFToken() {
	go func() {
		b, err := securestore.Get(hfTokenKey)
		if err != nil {
			return
		}
		s.hfToken.Store(strings.TrimSpace(string(b)))
		s.App.Post(func() {}) // redraw: Settings shows whether a token is set
	}()
}

// SetHFToken saves the Hugging Face token ("" removes it).
func (s *Store) SetHFToken(tok string) {
	tok = strings.TrimSpace(tok)
	s.hfToken.Store(tok)
	go func() {
		var err error
		if tok == "" {
			err = securestore.Delete(hfTokenKey)
		} else {
			err = securestore.Set(hfTokenKey, []byte(tok))
		}
		if err != nil && !errors.Is(err, securestore.ErrNotFound) {
			s.App.Post(func() { s.Error(err) })
		}
	}()
}

// HasHFToken reports whether a token is set.
func (s *Store) HasHFToken() bool { return s.HFToken() != "" }

// HFToken is the Hugging Face token, "" when none is set. Safe from any
// goroutine.
func (s *Store) HFToken() string {
	tok, _ := s.hfToken.Load().(string)
	return tok
}

// tokenFor gives the bearer token for a host: the Hugging Face token for
// huggingface.co only.
func (s *Store) tokenFor(host string) string {
	if host == "huggingface.co" || strings.HasSuffix(host, ".huggingface.co") {
		return s.HFToken()
	}
	return ""
}

type missingCache struct {
	items []download.Item
	at    time.Time
}

// Missing is MissingDownloads, rechecked at most every second.
func (s *Store) Missing(e *library.Entry) []download.Item {
	if e == nil {
		return nil
	}
	if s.missing == nil {
		s.missing = map[*library.Entry]missingCache{}
	}
	if c, ok := s.missing[e]; ok && time.Since(c.at) < time.Second {
		return c.items
	}
	items := MissingDownloads(e)
	s.missing[e] = missingCache{items, time.Now()}
	return items
}

// OnlyDownloadIssues reports whether every error of an entry is a file
// waiting to be downloaded.
func OnlyDownloadIssues(e *library.Entry) bool {
	for _, is := range e.Issues {
		if is.Severity == manifest.Error && is.Fix != manifest.FixDownload {
			return false
		}
	}
	return true
}
