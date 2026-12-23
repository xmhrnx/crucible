package components

import (
	"testing"

	"crucible/internal/remote"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
)

func TestProfileSelectionAndDiscovery(t *testing.T) {
	cfg, err := settings.LoadMobile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Remotes = []settings.RemoteProfile{
		{ID: "home", Name: "Home", Credential: true, Remote: settings.Remote{Provider: remote.Crucible, URL: "https://192.168.1.2:7880", Certificate: "public certificate\n"}},
		{ID: "cloud", Name: "Cloud", Credential: true, Remote: settings.Remote{Provider: remote.Images, URL: "https://example.org/v1", Models: "gpt-image-1"}},
	}
	r := NewRemoteSection(&store.Store{Settings: cfg})
	if r.selected().ID != "home" || r.secret.Text() != "" || r.config() != cfg.Remotes[0].Remote {
		t.Fatal("initial profile")
	}
	r.secret.SetText("temporary")
	r.selectProfile(2)
	if r.secret.Text() != "" || r.selected().ID != "cloud" || r.config() != cfg.Remotes[1].Remote {
		t.Fatal("profile selection retained stale fields")
	}
	r.address.SetText("https://other.example.org/v1")
	if key, err := r.credential(r.config())(); key != "" || err != nil {
		t.Fatal("address change accessed old credential")
	}
	r.selectProfile(1)
	r.secret.SetText("temporary")
	r.selectURL(cfg.Remotes[0].URL)
	if r.selected().ID != "" || r.secret.Text() != "" || r.certificate.Text() != "" || r.name.Text() != "" || r.config().URL != cfg.Remotes[0].URL {
		t.Fatal("discovery reused a profile")
	}
	r.name.SetText("HOME")
	r.saveProfile()
	if r.message == "" || r.busy != "" {
		t.Fatal("duplicate name accepted")
	}
}
