package settings

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/settings"
	"crucible/internal/ui/store"
)

func TestWebPasswordControls(t *testing.T) {
	dir := t.TempDir()
	cfg, err := settings.LoadMobile(dir) // isolate settings from the user's profile
	if err != nil {
		t.Fatal(err)
	}
	s := &store.Store{Settings: cfg, Toasts: giode.Toaster()}
	p := newWebPassword(s)
	p.required.Toggle()
	if !p.open || p.required.Checked() || s.HasWebPassword() {
		t.Fatal("setup must not indicate protection until a password is saved")
	}
	p.submit()
	if p.message == "" || !p.open {
		t.Fatal("empty password was accepted")
	}
	const secret = " private phrase "
	p.password.SetText(secret)
	p.repeat.SetText("other")
	p.submit()
	if p.message == "" || !p.open || s.HasWebPassword() {
		t.Fatal("mismatched passwords were accepted")
	}
	p.repeat.SetText(secret)
	p.submit()
	p.View()
	if !p.required.Checked() || p.open || p.password.Text() != "" || p.repeat.Text() != "" {
		t.Fatal("saved password did not update switch and clear the fields")
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil || bytes.Contains(data, []byte("private phrase")) || !bytes.Contains(data, []byte("password_hash")) {
		t.Fatal("expected only a saved password hash")
	}
	restored, err := settings.LoadMobile(dir)
	if err != nil || restored.Web.PasswordHash != cfg.Web.PasswordHash {
		t.Fatal("saved password did not survive reload")
	}
	p.edit()
	p.password.SetText("discard this edit")
	p.open = false // Escape or click outside
	p.View()
	if p.password.Text() != "" {
		t.Fatal("dismissal retained the draft password")
	}
	p.edit()
	p.submit()
	p.close()
	p.required.Toggle()
	if !p.required.Checked() || !s.HasWebPassword() || cfg.Web.PasswordHash != restored.Web.PasswordHash {
		t.Fatal("empty edit, cancellation or unconfirmed removal disabled protection")
	}
	if err := s.RemoveWebPassword(); err != nil {
		t.Fatal(err)
	}
	p.View()
	if p.required.Checked() {
		t.Fatal("switch still checked after password removal")
	}
	restored, err = settings.LoadMobile(dir)
	if err != nil || restored.Web.PasswordHash != "" {
		t.Fatal("password removal did not survive reload")
	}
}

func TestWebPasswordSaveFailurePreservesProtection(t *testing.T) {
	dir := t.TempDir()
	cfg, err := settings.LoadMobile(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Web.PasswordHash = "existing"
	s := &store.Store{Settings: cfg}
	if err := os.Mkdir(filepath.Join(dir, "settings.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveWebPassword(); err == nil || cfg.Web.PasswordHash != "existing" {
		t.Fatal("failed save silently disabled password protection")
	}
}
