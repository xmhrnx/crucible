package components

import (
	"fmt"
	"strings"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/remote"
	"crucible/internal/settings"
)

func (r *RemoteSection) accepts(provider string) bool {
	return (provider == remote.Chat) == r.enhancers
}

// Indices are local to each picker, even when the other section adds,
// edits or removes a profile in the shared secure store.
func (r *RemoteSection) entries(yield func(int, settings.RemoteProfile) bool) {
	index := 0
	for _, p := range r.s.Settings.Remotes {
		if r.accepts(p.Provider) {
			index++
			if !yield(index, p) {
				return
			}
		}
	}
}

func (r *RemoteSection) names() []string {
	names := []string{r.addLabel}
	for _, p := range r.entries {
		names = append(names, p.Name)
	}
	return names
}

func (r *RemoteSection) profileAt(index int) settings.RemoteProfile {
	if index > 0 {
		for i, p := range r.entries {
			if i == index {
				return p
			}
		}
	}
	return settings.RemoteProfile{}
}

func (r *RemoteSection) selected() settings.RemoteProfile { return r.profileAt(r.profileIndex) }

func (r *RemoteSection) chooseProfile(i int) {
	if i == 0 {
		r.beginAdding()
		return
	}
	r.selectProfile(i)
}

func (r *RemoteSection) selectProfile(i int) {
	r.profileIndex = i
	r.saved.SetSelected(i)
	p := r.selected()
	r.fillProfile(p.Remote, p.Name, r.profiles.Workflow(p))
}

func (r *RemoteSection) fillProfile(cfg settings.Remote, name, workflow string) {
	r.index = 0
	if r.enhancers && cfg.Provider == "" {
		cfg.Provider, cfg.URL = remote.Chat, r.options[0].base
	}
	for j, opt := range r.options {
		if opt.id == cfg.Provider && (!r.enhancers || opt.base == cfg.URL || j == len(r.options)-1) {
			r.index = j
			break
		}
	}
	r.provider.SetSelected(r.index)
	r.name.SetText(name)
	r.address.SetText(cfg.URL)
	r.models.SetText(cfg.Models)
	r.secret.SetText("")
	r.certificate, r.certificateURL = cfg.Certificate, cfg.URL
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
	if r.previous != nil || r.busy != "" {
		return
	}
	r.previous = &remoteDraft{
		selected: r.profileIndex, config: r.config(), name: r.name.Text(),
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
	r.profileIndex = prev.selected
	r.saved.SetSelected(prev.selected)
	r.fillProfile(prev.config, prev.name, prev.workflow)
	r.forget = prev.forget
}

func (r *RemoteSection) addressChanged(address string) {
	r.secret.SetText("")
	if strings.TrimRight(strings.TrimSpace(address), "/") != r.certificateURL {
		r.certificate = ""
	}
	r.message = ""
}

func (r *RemoteSection) selectURL(url string) {
	// Discovery never selects an existing key, even for a recycled LAN IP.
	if r.selected().ID != "" {
		r.beginAdding()
	} else {
		name := r.name.Text()
		r.selectProfile(0)
		r.name.SetText(name)
	}
	r.address.SetText(url)
}

func (r *RemoteSection) config() settings.Remote {
	cfg := settings.Remote{Provider: r.options[r.index].id, URL: strings.TrimRight(strings.TrimSpace(r.address.Text()), "/"), Models: r.models.Text()}
	if cfg.URL == r.certificateURL {
		cfg.Certificate = r.certificate
	}
	return cfg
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
	if r.s.Connected(name) {
		r.message = "This connection name is already in use."
		return
	}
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
	r.prepareProfile(previous, cfg, name, workflow, r.credential(cfg), false)
}

func (r *RemoteSection) prepareProfile(previous settings.RemoteProfile, cfg settings.Remote, name, workflow string, credential func() (string, error), connect bool) {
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
			if r.commitProfile(previous, next) && connect {
				r.start()
			}
		})
	}()
}

func (r *RemoteSection) commitProfile(previous, next settings.RemoteProfile) bool {
	if err := r.s.Settings.ReplaceRemote(previous.ID, next); err != nil {
		r.cleanup(next)
		r.message = err.Error()
		return false
	}
	r.cleanup(previous)
	r.saved.SetOptions(r.names()...)
	r.previous = nil
	for i, p := range r.entries {
		if p.ID == next.ID {
			r.selectProfile(i)
			break
		}
	}
	r.s.Toast(giode.ToastSuccess, "Saved %s", next.Name)
	return true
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
