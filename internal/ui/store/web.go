package store

import (
	"fmt"
	"path/filepath"
	"strings"

	"crucible/internal/webui"
)

// StartWeb creates the web server and starts it when Settings have it on.
func (s *Store) StartWeb() {
	s.Web = webui.New(NewWebHost(s), s.App.Post, filepath.Join(s.TempDir(), "web-uploads"))
	s.ApplyWeb()
}

// ApplyWeb starts, restarts or stops the web server to match Settings.
func (s *Store) ApplyWeb() {
	if s.Web == nil {
		return
	}
	cfg := s.Settings.Web
	err := s.Web.Apply(webui.Config{Port: cfg.Port, LAN: cfg.LAN, PasswordHash: cfg.PasswordHash}, cfg.Enabled)
	if err != nil {
		s.Error(fmt.Errorf("web server: %w", err))
	}
}

// StopWeb shuts the web server down (when the app quits).
func (s *Store) StopWeb() {
	if s.Web != nil {
		s.Web.Stop()
	}
}

// NotifyWeb tells browsers watching the app that something changed.
func (s *Store) NotifyWeb() {
	if s.Web != nil {
		s.Web.Notify()
	}
}

// HasWebPassword reports whether browsers must sign in.
func (s *Store) HasWebPassword() bool { return s.Settings.Web.PasswordHash != "" }

// SetWebPassword sets the password browsers sign in with ("" removes it).
// Only a salted hash is saved. Browsers signed in with the old password
// sign in again.
func (s *Store) SetWebPassword(pw string) error {
	pw = strings.TrimSpace(pw)
	hash := ""
	if pw != "" {
		var err error
		if hash, err = webui.HashPassword(pw); err != nil {
			return err
		}
	}
	s.Settings.Web.PasswordHash = hash
	s.SaveSettings()
	s.ApplyWeb()
	return nil
}
