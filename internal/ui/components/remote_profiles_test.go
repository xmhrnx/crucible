package components

import (
	"slices"
	"testing"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/remote"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
)

func TestAddConnectionDuringRemoteJob(t *testing.T) {
	giode.UseGofont()
	dir := t.TempDir()
	cfg, err := settings.LoadMobile(dir)
	if err != nil {
		t.Fatal(err)
	}
	active := settings.RemoteProfile{ID: "cloud", Name: "Cloud", Credential: true, Remote: settings.Remote{
		Provider: remote.Fal, URL: "https://queue.fal.run", Models: "fal-ai/flux/schnell",
	}}
	cfg.Remotes = []settings.RemoteProfile{active}
	client, err := remote.Connect(t.Context(), active.Name, active.Remote, "session-key", "")
	if err != nil {
		t.Fatal(err)
	}
	job := &jobs.Job{Remote: client.Models[0]}
	s := &store.Store{Settings: cfg, Runner: &jobs.Runner{Current: job}, Toasts: giode.Toaster()}
	if err := s.UseRemote(client); err != nil {
		t.Fatal(err)
	}
	r := NewRemoteSection(s)
	labels := func(width int) []string {
		var out []string
		for _, n := range renderComponents(r.View(), width, 1600, 1) {
			out = append(out, n.Label)
		}
		return out
	}
	for _, width := range []int{288, 820} {
		if !slices.Contains(labels(width), "New connection") {
			t.Fatalf("missing add action at width %d", width)
		}
	}
	r.beginAdding()
	if r.selected().ID != "" || r.config().URL != "" || r.secret.Text() != "" || r.models.Text() != "" {
		t.Fatal("new connection inherited active settings")
	}
	if got := labels(288); !slices.Contains(got, "Save") || !slices.Contains(got, "Cancel") || !slices.Contains(got, "Connect") || slices.Contains(got, "Delete") {
		t.Fatalf("unexpected actions while connected: %v", got)
	}
	r.secret.SetText("discard")
	r.finishAdding()
	if r.secret.Text() != "" || r.selected() != active || r.config() != active.Remote {
		t.Fatal("cancel did not restore the original profile")
	}
	r.beginAdding()
	r.selectURL("https://192.168.1.2:7880")
	r.name.SetText("Home")
	next, err := r.profiles.Prepare(r.name.Text(), r.config(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	r.commitProfile(r.selected(), next)
	if !slices.Equal(s.Connections, []*remote.Client{client}) || s.Runner.Current != job || r.selected() != next || r.previous != nil {
		t.Fatal("saving interrupted the current session")
	}
	reloaded, err := settings.LoadMobile(dir)
	if err != nil || !slices.Equal(reloaded.Remotes, []settings.RemoteProfile{active, next}) {
		t.Fatalf("expected both profiles after reload: %v", err)
	}
	s.Runner.Current = nil
	s.Disconnect(client)
	r.selectProfile(2)
	if r.selected() != next || r.config() != next.Remote {
		t.Fatal("new connection unavailable after disconnect")
	}
}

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
