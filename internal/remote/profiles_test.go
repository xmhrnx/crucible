package remote

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmhrnx/giode/v2/system/securestore"

	"crucible/internal/settings"
)

func testProfiles(dir string) Profiles {
	items := map[string][]byte{}
	return Profiles{dir: dir,
		get: func(name string) ([]byte, error) {
			b, ok := items[name]
			if !ok {
				return nil, securestore.ErrNotFound
			}
			return bytes.Clone(b), nil
		},
		set:    func(name string, b []byte) error { items[name] = bytes.Clone(b); return nil },
		remove: func(name string) error { delete(items, name); return nil },
	}
}

func TestSavedConnections(t *testing.T) {
	dir := t.TempDir()
	s, err := settings.LoadMobile(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := testProfiles(s.WorkflowDir())
	if os.Getenv("CRUCIBLE_TEST_KEYRING") == "1" {
		securestore.Service = "app.crucible.credential-test"
		v = NewProfiles(s.WorkflowDir())
	}
	// Distinct credentials on the same endpoint must not collide.
	cfg := settings.Remote{Provider: Images, URL: "https://example.org/v1/", Models: "test-model"}
	passwords := []string{"test-key-one", "test-key-two"}
	for i, name := range []string{"Work", "Home"} {
		p, err := v.Prepare(name, cfg, passwords[i], "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = v.Delete(p) })
		if err := s.ReplaceRemote("", p); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err = settings.LoadMobile(dir)
	if err != nil || len(s.Remotes) != 2 {
		t.Fatal("profiles not restored", err)
	}
	for i, p := range s.Remotes {
		if bytes.Contains(data, []byte(passwords[i])) {
			t.Fatal("plaintext in settings")
		}
		if key, err := v.Credential(p, p.Remote); err != nil || key != passwords[i] {
			t.Fatal("credential mismatch", err)
		}
		for _, alter := range []func(*settings.RemoteProfile){
			func(x *settings.RemoteProfile) { x.URL = "https://other.example.org" },
			func(x *settings.RemoteProfile) { x.Provider = Videos },
			func(x *settings.RemoteProfile) { x.Certificate = "replaced" },
		} {
			changed := p
			alter(&changed)
			if key, err := v.Credential(p, changed.Remote); err == nil || key != "" {
				t.Fatal("reused credential for changed endpoint")
			}
			if key, err := v.Credential(changed, changed.Remote); err == nil || key != "" {
				t.Fatal("tampered settings redirected a credential")
			}
		}
	}
	a, b := s.Remotes[0], s.Remotes[1]
	if err := v.Delete(a); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceRemote(a.ID, settings.RemoteProfile{}); err != nil {
		t.Fatal(err)
	}
	if key, err := v.Credential(a, a.Remote); err == nil || key != "" {
		t.Fatal("deleted password remains")
	}
	if key, err := v.Credential(b, b.Remote); err != nil || key != passwords[1] {
		t.Fatal("deleting one removed another")
	}
}

func TestSavedWorkflowAndUnavailableKeyring(t *testing.T) {
	dir := t.TempDir()
	v := testProfiles(dir)
	path := file(t, "workflow.json", []byte(`{"1":{"class_type":"SaveImage","inputs":{}}}`))
	cfg := settings.Remote{Provider: Comfy, URL: "http://192.168.1.10:8188"}
	v.set = func(string, []byte) error { return errors.New("locked") }
	if p, err := v.Prepare("Home", cfg, "test-password", path); err == nil || p.ID != "" {
		t.Fatal("silently saved without secure storage")
	}
	if files, _ := os.ReadDir(dir); len(files) > 0 {
		t.Fatal("failed save left files")
	}
	p, err := v.Prepare("Home", cfg, "", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := workflowData(v.Workflow(p)); err != nil {
		t.Fatal("workflow lost with temporary input", err)
	}
	if err := v.Delete(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(v.Workflow(p)); !os.IsNotExist(err) {
		t.Fatal("private copy not deleted")
	}
	if _, err := v.Prepare("Unsafe", settings.Remote{Provider: Images, URL: "https://user:pass@example.org"}, "", ""); err == nil {
		t.Fatal("accepted password in URL")
	}
}

func TestSavedCrucibleReconnect(t *testing.T) {
	_, cfg := hostServer(t, false)
	v := testProfiles(t.TempDir())
	p, err := v.Prepare("GPU", cfg, "test-pass", "")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		secret, err := v.Credential(p, p.Remote)
		if err != nil {
			t.Fatal(err)
		}
		c, err := Connect(t.Context(), p.Name, p.Remote, secret, "")
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
}
