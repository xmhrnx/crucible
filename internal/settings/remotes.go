package settings

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

func (s *Settings) WorkflowDir() string {
	dir := Dir()
	if s.path != "" {
		dir = filepath.Dir(s.path)
	}
	return filepath.Join(dir, "remote-workflows")
}

// ReplaceRemote commits metadata only after the new profile's private
// data is ready. An empty next profile removes the previous one.
func (s *Settings) ReplaceRemote(previous string, next RemoteProfile) error {
	list := slices.Clone(s.Remotes)
	i := slices.IndexFunc(list, func(p RemoteProfile) bool { return p.ID == previous })
	if previous != "" && i < 0 {
		return errors.New("connection no longer exists")
	}
	if next.ID != "" {
		if slices.ContainsFunc(list, func(p RemoteProfile) bool { return p.ID != previous && strings.EqualFold(p.Name, next.Name) }) {
			return errors.New("choose a different connection name")
		}
		if previous == "" {
			list = append(list, next)
		} else {
			list[i] = next
		}
	} else if i >= 0 {
		list = slices.Delete(list, i, i+1)
	}
	old := s.Remotes
	s.Remotes = list
	if err := s.Save(); err != nil {
		s.Remotes = old
		return err
	}
	return nil
}
