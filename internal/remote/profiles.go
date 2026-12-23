package remote

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xmhrnx/giode/v2/system/securestore"

	"crucible/internal/settings"
)

// Profiles runs on background goroutines. A platform keyring may prompt
// the user to unlock it, and can be unavailable on headless Linux.
type Profiles struct {
	dir    string
	get    func(string) ([]byte, error)
	set    func(string, []byte) error
	remove func(string) error
}

func NewProfiles(dir string) Profiles {
	return Profiles{dir: dir, get: securestore.Get, set: securestore.Set, remove: securestore.Delete}
}

// Bind the lookup to both the profile and its trust settings. Even editing
// settings.json cannot redirect a stored key to another destination.
func credentialKey(p settings.RemoteProfile) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{p.ID, p.Provider, p.URL, p.Certificate}, "\x00")))
	return fmt.Sprintf("remote-%x", sum)
}

func SameServer(a, b settings.Remote) bool {
	return a.Provider == b.Provider && a.URL == b.URL && a.Certificate == b.Certificate
}

func (v Profiles) Credential(p settings.RemoteProfile, cfg settings.Remote) (string, error) {
	if !p.Credential {
		return "", nil
	}
	if !SameServer(p.Remote, cfg) {
		return "", errors.New("server details changed. Enter the credential for this server")
	}
	b, err := v.get(credentialKey(p))
	if errors.Is(err, securestore.ErrNotFound) {
		return "", errors.New("saved credential unavailable on this device. Enter it again and save")
	}
	if err != nil {
		return "", fmt.Errorf("reading secure storage: %w", err)
	}
	defer clear(b)
	return string(b), nil
}

func (v Profiles) Workflow(p settings.RemoteProfile) string {
	if !safeID.MatchString(p.ID) || !filepath.IsLocal(p.Workflow) || filepath.Base(p.Workflow) != p.Workflow || p.Workflow == "." {
		return ""
	}
	return filepath.Join(v.dir, p.ID, p.Workflow)
}

// Prepare writes a fresh entry. Keep the previous credential usable until
// the settings file has committed, even when changing passwords.
func (v Profiles) Prepare(name string, cfg settings.Remote, secret, workflow string) (settings.RemoteProfile, error) {
	var empty settings.RemoteProfile
	name = strings.TrimSpace(name)
	if name == "" {
		return empty, errors.New("enter a connection name to save")
	}
	c, err := newClient(cfg)
	if err != nil {
		return empty, err
	}
	p := settings.RemoteProfile{Remote: c.Config(), ID: rand.Text(), Name: name, Credential: secret != ""}
	c.Close()
	if p.Provider == Comfy {
		data, err := workflowData(workflow)
		if err != nil {
			return empty, err
		}
		if _, err = readGraph(data); err != nil {
			return empty, err
		}
		p.Workflow = filepath.Base(workflow)
		dest := v.Workflow(p)
		if dest == "" {
			return empty, errors.New("invalid workflow name")
		}
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return empty, err
		}
		if err = os.WriteFile(dest, data, 0600); err != nil {
			_ = v.removeWorkflow(p)
			return empty, err
		}
	}
	if p.Credential {
		if err = v.set(credentialKey(p), []byte(secret)); err != nil {
			_ = v.removeWorkflow(p)
			return empty, fmt.Errorf("credential not saved. Unlock the device credential store or connect for this session: %w", err)
		}
	}
	return p, nil
}

func (v Profiles) removeWorkflow(p settings.RemoteProfile) error {
	if path := v.Workflow(p); path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		_ = os.Remove(filepath.Dir(path))
	}
	return nil
}

func (v Profiles) Delete(p settings.RemoteProfile) error {
	if p.Credential {
		if err := v.remove(credentialKey(p)); err != nil && !errors.Is(err, securestore.ErrNotFound) {
			return fmt.Errorf("removing saved credential: %w", err)
		}
	}
	return v.removeWorkflow(p)
}
