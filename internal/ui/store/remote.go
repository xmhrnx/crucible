package store

import (
	"context"
	"reflect"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/library"
	"crucible/internal/remote"
)

// Remote entries belong to this native session only. Keep the filesystem
// watcher, manifest editor and web server limited to the local library.
func (s *Store) RemoteModel(path string) *remote.Model {
	if s.Remote != nil && strings.HasPrefix(path, "remote://") {
		for _, m := range s.Remote.Models {
			if m.Entry.Doc.Path == path {
				return m
			}
		}
	}
	return nil
}

func (s *Store) Models() []*library.Entry {
	if s.Remote == nil {
		return s.Entries
	}
	out := make([]*library.Entry, 0, len(s.Remote.Models)+len(s.Entries))
	for _, m := range s.Remote.Models {
		out = append(out, m.Entry)
	}
	return append(out, s.Entries...)
}

func (s *Store) UseRemote(c *remote.Client) {
	s.Remote = c
	s.Settings.Remote = c.Config()
	s.SaveSettings()
	first := c.Models[0]
	for _, m := range c.Models {
		if m.Problem == "" {
			first = m
			break
		}
	}
	s.Select(first.Entry.Doc.Path)
	s.Go(ScreenRun)
}

func (s *Store) RemoteBusy() bool {
	if j := s.Runner.Current; j != nil && j.Remote != nil {
		return true
	}
	for _, j := range s.Runner.Queue {
		if j.Remote != nil {
			return true
		}
	}
	return false
}

func (s *Store) Disconnect() {
	if s.Remote == nil || s.RemoteBusy() {
		return
	}
	if s.RemoteModel(s.Active) != nil {
		s.Active = s.Settings.LastManifest
		if s.Entry(s.Active) == nil && len(s.Entries) > 0 {
			s.Active = s.Entries[0].Doc.Path
		}
		s.Viewing = ""
		s.Painting = false
	}
	for _, m := range s.Remote.Models {
		delete(s.forms, m.Entry.Doc.Path)
	}
	go s.Remote.Close()
	s.Remote = nil
}

func (s *Store) ApplyRemotePreset(f *Form, name string) {
	m := s.RemoteModel(f.Path)
	if m == nil {
		return
	}
	before := f.Values.Clone()
	rev := f.Rev
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		vals, err := m.Preset(ctx, name, before)
		s.App.Post(func() {
			if s.ActiveForm() != f || f.Rev != rev || !reflect.DeepEqual(f.Values.Clone(), before) {
				return
			}
			if err != nil {
				s.Error(err)
				return
			}
			f.Replace(vals)
			s.Toast(giode.ToastSuccess, "Preset “%s” applied", name)
		})
	}()
}
