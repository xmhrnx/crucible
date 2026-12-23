package store

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/library"
	"crucible/internal/remote"
)

// Remote models stay out of the filesystem watcher, editor and web server.
func (s *Store) RemoteModel(path string) *remote.Model { return s.remoteModels[path] }

func (s *Store) Models() []*library.Entry {
	if len(s.remoteModels) == 0 {
		return s.Entries
	}
	out := make([]*library.Entry, 0, len(s.remoteModels)+len(s.Entries))
	for _, c := range s.Connections {
		if c.Config().Provider == remote.Chat {
			continue
		}
		for _, m := range c.Models {
			out = append(out, m.Entry)
		}
	}
	return append(out, s.Entries...)
}

func (s *Store) Connected(name string) bool {
	return slices.ContainsFunc(s.Connections, func(c *remote.Client) bool { return strings.EqualFold(c.Name, name) })
}

// UseRemote registers a connected client without replacing other sessions
// or changing the form the user is editing when adding another server.
func (s *Store) UseRemote(c *remote.Client) error {
	if s.Connected(c.Name) {
		return fmt.Errorf("%q is already connected. Choose another connection name", c.Name)
	}
	if len(c.Models) == 0 {
		return fmt.Errorf("no models found on %s", c.Name)
	}
	s.Connections = append(s.Connections, c)
	if c.Config().Provider == remote.Chat {
		return nil
	}
	first := len(s.remoteModels) == 0
	if s.remoteModels == nil {
		s.remoteModels = make(map[string]*remote.Model)
	}
	for _, m := range c.Models {
		s.remoteModels[m.Entry.Doc.Path] = m
	}
	if first {
		s.Select(firstRemotePath(c))
		s.Go(ScreenRun)
	}
	return nil
}

func firstRemotePath(c *remote.Client) string {
	for _, m := range c.Models {
		if m.Problem == "" {
			return m.Entry.Doc.Path
		}
	}
	return c.Models[0].Entry.Doc.Path
}

func (s *Store) RemoteBusy(c *remote.Client) bool {
	if s.enhancing[c] > 0 || s.WorkflowUses != nil && s.WorkflowUses(c) {
		return true
	}
	uses := func(j *jobs.Job) bool {
		if j == nil {
			return false
		}
		m, ok := j.Remote.(*remote.Model)
		return ok && m.Connection() == c
	}
	return uses(s.Runner.Current) || slices.ContainsFunc(s.Runner.Queue, uses)
}

func (s *Store) Disconnect(c *remote.Client) {
	i := slices.Index(s.Connections, c)
	if i < 0 || s.RemoteBusy(c) {
		return
	}
	active := s.RemoteModel(s.Active)
	s.Connections = slices.Delete(s.Connections, i, i+1)
	for _, m := range c.Models {
		delete(s.forms, m.Entry.Doc.Path)
		delete(s.remoteModels, m.Entry.Doc.Path)
	}
	if active != nil && active.Connection() == c {
		s.Active = s.Settings.LastManifest
		if len(s.remoteModels) > 0 {
			for _, other := range s.Connections {
				if other.Config().Provider != remote.Chat {
					s.Active = firstRemotePath(other)
					break
				}
			}
		} else if s.Entry(s.Active) == nil {
			s.Active = ""
			if len(s.Entries) > 0 {
				s.Active = s.Entries[0].Doc.Path
			}
		}
		s.Viewing = ""
		s.Painting = false
	}
	go c.Close()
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
			if (!f.Workflow && s.ActiveForm() != f) || f.Rev != rev || !reflect.DeepEqual(f.Values.Clone(), before) {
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
