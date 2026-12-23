package store

import (
	"context"
	"time"

	"crucible/internal/remote"
)

// Prompt models have separate selectors. They must never be submitted
// to the image/video queue or exposed through the web server.
func (s *Store) TextModels() []*remote.Model {
	var models []*remote.Model
	for _, c := range s.Connections {
		if c.Config().Provider == remote.Chat {
			models = append(models, c.Models...)
		}
	}
	return models
}

func (s *Store) TextModel(path string) *remote.Model {
	for _, m := range s.TextModels() {
		if m.Entry.Doc.Path == path {
			return m
		}
	}
	return nil
}

func (s *Store) Enhance(m *remote.Model, prompt, instructions string, done func(string, error)) context.CancelFunc {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	if s.enhancing == nil {
		s.enhancing = make(map[*remote.Client]int)
	}
	c := m.Connection()
	s.enhancing[c]++
	go func() {
		text, err := m.Enhance(ctx, prompt, instructions)
		s.Runner.Client.Post(func() {
			defer cancel()
			s.enhancing[c]--
			if s.enhancing[c] == 0 {
				delete(s.enhancing, c)
			}
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			done(text, err)
		})
	}()
	return cancel
}

func (s *Store) OpenEnhancers() {
	s.Go(ScreenSettings)
	if s.OnEnhancers != nil {
		s.OnEnhancers()
	}
}
