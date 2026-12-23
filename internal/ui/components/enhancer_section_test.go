package components

import (
	"slices"
	"strings"
	"testing"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/jobs"
	"crucible/internal/remote"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
)

func connectionLabels(r *RemoteSection, width int) string {
	var labels []string
	for _, node := range renderComponents(r.View(), width, 2200, 1) {
		labels = append(labels, node.Label)
	}
	return strings.Join(labels, "\n")
}

func TestSeparateEnhancers(t *testing.T) {
	giode.UseGofont()
	cfg, err := settings.LoadMobile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	chat := settings.RemoteProfile{ID: "chat", Name: "Local writer", Remote: settings.Remote{Provider: remote.Chat, URL: "http://127.0.0.1:11434/v1", Models: "small"}}
	gen := settings.RemoteProfile{ID: "images", Name: "Workshop", Remote: settings.Remote{Provider: remote.Fal, URL: "https://queue.fal.run", Models: "fal-ai/flux/schnell"}}
	other := settings.RemoteProfile{ID: "chat2", Name: "Studio chat", Remote: settings.Remote{Provider: remote.Chat, URL: "https://studio.example/v1", Models: "big"}, Credential: true}
	cfg.Remotes = []settings.RemoteProfile{chat, gen, other}
	s := &store.Store{Settings: cfg, Runner: &jobs.Runner{}, Toasts: giode.Toaster()}
	r, e := NewRemoteSection(s), NewEnhancerSection(s)
	if !slices.Equal(r.names(), []string{"New connection", gen.Name}) || !slices.Equal(e.names(), []string{"Add enhancer", chat.Name, other.Name}) || r.selected() != gen || e.selected() != chat {
		t.Fatal("connections were not separated")
	}
	e.selectProfile(2)
	if e.config() != other.Remote || e.secret.Text() != "" {
		t.Fatal("saved chat configuration was lost")
	}
	for _, p := range []settings.RemoteProfile{chat, gen} {
		c, err := remote.Connect(t.Context(), p.Name, p.Remote, "session-key", "")
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if err = s.UseRemote(c); err != nil {
			t.Fatal(err)
		}
	}
	for _, width := range []int{288, 820} {
		a, b := connectionLabels(r, width), connectionLabels(e, width)
		if strings.Contains(a, chat.Name) || !strings.Contains(a, gen.Name) || !strings.Contains(b, chat.Name) || strings.Contains(b, gen.Name) || !strings.Contains(b, "Add enhancer") {
			t.Fatalf("sessions mixed at width %d: %s / %s", width, a, b)
		}
	}
	e.beginAdding()
	if e.config() != (settings.Remote{Provider: remote.Chat, URL: chat.URL}) || e.secret.Text() != "" {
		t.Fatal("add did not open clean Ollama form")
	}
	e.secret.SetText("temporary")
	e.choose(1)
	if e.config().URL != "http://127.0.0.1:1234/v1" || e.secret.Text() != "" {
		t.Fatal("LM Studio inherited credentials")
	}
	e.choose(2)
	if e.config().URL != "https://api.openai.com/v1" {
		t.Fatal(e.config())
	}
	e.name.SetText("Another writer")
	next, err := e.profiles.Prepare(e.name.Text(), e.config(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !e.commitProfile(e.selected(), next) || e.selected() != next || r.selected() != gen || len(s.Connections) != 2 {
		t.Fatal("saving affected another section")
	}
}

func TestNoManualCertificateTransfer(t *testing.T) {
	giode.UseGofont()
	cfg, err := settings.LoadMobile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &store.Store{Settings: cfg}
	for _, r := range []*RemoteSection{NewRemoteSection(s), NewEnhancerSection(s)} {
		r.beginAdding()
		for i, p := range r.options {
			r.choose(i)
			r.address.SetText("https://192.168.0.10:7880")
			if (p.id == remote.Chat) != r.enhancers {
				t.Fatalf("unexpected provider %q", p.name)
			}
			for _, width := range []int{288, 820} {
				view := connectionLabels(r, width)
				if !strings.Contains(view, "Connect") || strings.Contains(view, "PEM") || strings.Contains(view, "Web access") || strings.Contains(view, "certificate") || (p.id != remote.Crucible && strings.Contains(view, "Nearby Crucible")) {
					t.Fatalf("incorrect controls for %s: %s", p.name, view)
				}
			}
		}
	}
}

func TestReviewSavedServer(t *testing.T) {
	giode.UseGofont()
	cfg, err := settings.LoadMobile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Remotes = []settings.RemoteProfile{{ID: "chat", Name: "Local writer", Remote: settings.Remote{Provider: remote.Chat, URL: "https://127.0.0.1/v1"}, Credential: true}}
	r := NewEnhancerSection(&store.Store{Settings: cfg})
	r.review = &remote.CertificateReview{Server: r.config(), Certificate: "new", Fingerprint: "01 02 03"}
	if got := connectionLabels(r, 288); !strings.Contains(got, "Trust and save") || !strings.Contains(got, r.review.Fingerprint) || strings.Contains(got, "Web access") {
		t.Fatal(got)
	}
	r.secret.SetText("override")
	if r.canSaveTrust() {
		t.Fatal("overwriting a saved profile from an edited draft")
	}
	r.cancelReview()
	if r.secret.Text() != "" || r.review != nil || r.config().Certificate != "" {
		t.Fatal("cancelled review retained key or certificate")
	}
	cfg.Remotes[0].Certificate = "old"
	r.selectProfile(1)
	r.review = &remote.CertificateReview{Server: r.config(), Certificate: "new", Fingerprint: "04 05 06"}
	r.secret.SetText("old secret")
	if got := connectionLabels(r, 288); !strings.Contains(got, "Server certificate changed") || strings.Contains(got, "Trust and save") {
		t.Fatal(got)
	}
	r.approveServer(r.review)
	if r.review != nil || r.stop != nil || r.secret.Text() != "" || r.config().Certificate != "new" || r.selected().Certificate != "old" {
		t.Fatal("replaced an identity without explicit update")
	}
	if key, err := r.credential(r.config())(); key != "" || err != nil {
		t.Fatal("read an old saved key")
	}
	r.address.SetText("https://192.168.1.24/v1")
	if r.config().Certificate != "" {
		t.Fatal("trusted a new address with a previous certificate")
	}
}
