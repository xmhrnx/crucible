package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"crucible/internal/settings"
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
	err := s.Web.Apply(webui.Config{
		Port: cfg.Port, LAN: cfg.LAN, PasswordHash: cfg.PasswordHash,
		HTTPS: cfg.HTTPS, TLSDir: filepath.Join(settings.Dir(), "web-tls"),
	}, cfg.Enabled)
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

// SetWebPassword preserves spaces in passwords. A blank edit must never
// turn off protection, even if a browser is already connected.
func (s *Store) SetWebPassword(pw string) error {
	if strings.TrimSpace(pw) == "" {
		return errors.New("enter a password")
	}
	hash, err := webui.HashPassword(pw)
	if err != nil {
		return err
	}
	return s.saveWebPasswordHash(hash)
}

// RemoveWebPassword allows access without signing in after confirmation.
func (s *Store) RemoveWebPassword() error {
	return s.saveWebPasswordHash("")
}

func (s *Store) saveWebPasswordHash(hash string) error {
	previous := s.Settings.Web.PasswordHash
	s.Settings.Web.PasswordHash = hash
	if err := s.Settings.Save(); err != nil {
		s.Settings.Web.PasswordHash = previous
		return fmt.Errorf("saving web access settings: %w", err)
	}
	s.ApplyWeb()
	return nil
}
