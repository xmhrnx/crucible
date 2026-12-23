package fields

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/ui/elements"

	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/remote"
	"crucible/internal/settings"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

func TestReviewEnhancedPrompt(t *testing.T) {
	giode.UseGofont()
	theme.Apply("dark")
	if err := theme.RegisterIcons(); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"a small yellow flower"}}]}`)
	}))
	defer ts.Close()
	client, err := remote.Connect(t.Context(), "Local", settings.Remote{Provider: remote.Chat, URL: ts.URL, Models: "small"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	posted := make(chan func(), 2)
	r := jobs.NewRunner(worker.NewClient("", nil, func(f func()) { posted <- f }), settings.Defaults(), nil, t.TempDir())
	s := &store.Store{Runner: r}
	if err := s.UseRemote(client); err != nil {
		t.Fatal(err)
	}
	in := manifest.Input{Type: manifest.TypeText, ID: "prompt", Bind: manifest.Bind{"prompt"}, Multiline: true}
	form := &store.Form{Manifest: &manifest.Manifest{Inputs: []manifest.Input{in}}, Values: jobs.Values{"prompt": "flower"}}
	c := Ctx{S: s, F: form, In: in}
	f := newTextField(c).(*textField)
	f.panel = newEnhancer(c)
	f.open = true
	labels := func() []string {
		elements.BeginFrame()
		defer elements.EndFrame()
		elements.BeginSemantics()
		f.View().Layout(layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(288, 900))})
		var out []string
		for _, n := range elements.EndSemantics() {
			out = append(out, n.Label)
		}
		return out
	}
	e := f.panel
	e.model = client.Models[0].Entry.Doc.Path
	e.start()
	if !s.RemoteBusy(client) || !slices.Contains(labels(), "Cancel") {
		t.Fatal("missing cancellation")
	}
	form.Set("prompt", "a changed prompt")
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no enhanced prompt")
	}
	if e.unchanged() || form.Values["prompt"] != "a changed prompt" || e.suggestion.Text() != "a small yellow flower" || s.RemoteBusy(client) {
		t.Fatal("late reply overwrote an edit or left the connection busy")
	}
	if got := labels(); !slices.Contains(got, "Use prompt") {
		t.Fatalf("missing review action: %v", got)
	}
	form.Set("prompt", "flower")
	labels()
	e.suggestion.SetText("reviewed suggestion")
	e.use.Click()
	labels()
	if form.Values["prompt"] != "reviewed suggestion" || form.Rev != 1 {
		t.Fatal("reviewed prompt was not applied")
	}
}
