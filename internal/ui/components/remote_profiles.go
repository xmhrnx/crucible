package components

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/remote"
	"crucible/internal/settings"
)

func (r *RemoteSection) names() []string {
	names := []string{"New connection"}
	for _, p := range r.s.Settings.Remotes {
		names = append(names, p.Name)
	}
	return names
}

func (r *RemoteSection) selected() settings.RemoteProfile {
	if i := r.saved.Selected() - 1; i >= 0 && i < len(r.s.Settings.Remotes) {
		return r.s.Settings.Remotes[i]
	}
	return settings.RemoteProfile{}
}

func (r *RemoteSection) selectProfile(i int) {
	r.saved.SetSelected(i)
	p := r.selected()
	r.fillProfile(p.Remote, p.Name, r.profiles.Workflow(p))
}

func (r *RemoteSection) fillProfile(cfg settings.Remote, name, workflow string) {
	r.index = 0
	for j, opt := range providers {
		if opt.id == cfg.Provider {
			r.index = j
			break
		}
	}
	r.provider.SetSelected(r.index)
	r.name.SetText(name)
	r.address.SetText(cfg.URL)
	r.models.SetText(cfg.Models)
	r.secret.SetText("")
	r.certificate.SetText(cfg.Certificate)
	r.workflow = workflow
	r.message = ""
	r.forget = false
}

// The active session can be unsaved. Preserve its public fields without
// copying credentials into the new connection or changing the running client.
type remoteDraft struct {
	selected int
	config   settings.Remote
	name     string
	workflow string
	forget   bool
}

func (r *RemoteSection) beginAdding() {
	if r.previous != nil || r.busy != "" || r.s.Remote == nil {
		return
	}
	r.previous = &remoteDraft{
		selected: r.saved.Selected(), config: r.config(), name: r.name.Text(),
		workflow: r.workflow, forget: r.forget,
	}
	r.selectProfile(0)
}

func (r *RemoteSection) finishAdding() {
	prev := r.previous
	if prev == nil || r.busy != "" {
		return
	}
	r.previous = nil
	r.saved.SetSelected(prev.selected)
	r.fillProfile(prev.config, prev.name, prev.workflow)
	r.forget = prev.forget
}

func (r *RemoteSection) addressChanged(address string) {
	r.secret.SetText("")
	if address != r.selected().URL {
		r.certificate.SetText("")
	}
	r.message = ""
}

func (r *RemoteSection) selectURL(url string) {
	// Discovery never selects an existing key, even for a recycled LAN IP.
	name := r.name.Text()
	newProfile := r.selected().ID == ""
	r.selectProfile(0)
	if newProfile {
		r.name.SetText(name)
	}
	r.address.SetText(url)
}

func (r *RemoteSection) config() settings.Remote {
	return settings.Remote{Provider: providers[r.index].id, URL: strings.TrimRight(strings.TrimSpace(r.address.Text()), "/"), Models: r.models.Text(), Certificate: r.certificate.Text()}
}

// Snapshot UI fields before any potentially blocking keychain calls.
func (r *RemoteSection) credential(cfg settings.Remote) func() (string, error) {
	key, selected, store := r.secret.Text(), r.selected(), r.profiles
	if key != "" || r.forget || !remote.SameServer(selected.Remote, cfg) {
		return func() (string, error) { return key, nil }
	}
	return func() (string, error) { return store.Credential(selected, cfg) }
}

func (r *RemoteSection) saveProfile() {
	if r.stop != nil || r.busy != "" {
		return
	}
	previous := r.selected()
	cfg, name, workflow := r.config(), strings.TrimSpace(r.name.Text()), r.workflow
	if name == "" {
		r.message = "Enter a connection name to save."
		return
	}
	for _, other := range r.s.Settings.Remotes {
		if other.ID != previous.ID && strings.EqualFold(other.Name, name) {
			r.message = "Choose a different connection name."
			return
		}
	}
	credential := r.credential(cfg)
	r.busy = "Saving connection…"
	go func() {
		key, err := credential()
		var next settings.RemoteProfile
		if err == nil {
			next, err = r.profiles.Prepare(name, cfg, key, workflow)
		}
		r.s.App.Post(func() {
			r.busy = ""
			if err != nil {
				r.message = err.Error()
				return
			}
			r.commitProfile(previous, next)
		})
	}()
}

func (r *RemoteSection) commitProfile(previous, next settings.RemoteProfile) {
	if err := r.s.Settings.ReplaceRemote(previous.ID, next); err != nil {
		r.cleanup(next)
		r.message = err.Error()
		return
	}
	r.cleanup(previous)
	r.saved.SetOptions(r.names()...)
	if r.previous != nil {
		r.finishAdding()
	} else {
		r.selectProfile(slices.Index(r.s.Settings.Remotes, next) + 1)
	}
	r.s.Toast(giode.ToastSuccess, "Saved %s", next.Name)
}

func (r *RemoteSection) cleanup(p settings.RemoteProfile) {
	if p.ID == "" {
		return
	}
	go func() {
		if err := r.profiles.Delete(p); err != nil {
			r.s.App.Post(func() { r.s.Error(err) })
		}
	}()
}

func (r *RemoteSection) confirmDelete() {
	p := r.selected()
	if p.ID == "" {
		return
	}
	r.confirm.Ask("Delete connection?", fmt.Sprintf("Remove %s and its saved credential from this device? Generated files will stay in History.", p.Name), "Delete", func() {
		r.busy = "Deleting connection…"
		go func() {
			err := r.profiles.Delete(p)
			r.s.App.Post(func() {
				r.busy = ""
				if err == nil {
					err = r.s.Settings.ReplaceRemote(p.ID, settings.RemoteProfile{})
				}
				if err != nil {
					r.message = err.Error()
					return
				}
				r.saved.SetOptions(r.names()...)
				r.selectProfile(0)
			})
		}()
	})
}

func (r *RemoteSection) connectedLabel(c *remote.Client) string {
	label := providers[r.index].name
	if p := r.selected(); p.ID != "" && p.Remote == c.Config() {
		label = p.Name
	}
	if len(c.Models) == 1 {
		return label + " · 1 model"
	}
	return fmt.Sprintf("%s · %d models", label, len(c.Models))
}
