package store

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"crucible/internal/jobs"
	"crucible/internal/remote"
	"crucible/internal/settings"
)

func TestMultipleConnections(t *testing.T) {
	// Two profiles on one endpoint and a second server all offer the same model.
	server := func() string {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"data":[{"id":"gpt-image-1"},{"id":"gpt-image-2"}]}`)
		}))
		t.Cleanup(ts.Close)
		return ts.URL
	}
	shared, other := server(), server()
	s := &Store{Runner: &jobs.Runner{}, Settings: settings.Defaults(), forms: map[string]*Form{}}
	connect := func(name, url string) *remote.Client {
		t.Helper()
		c, err := remote.Connect(t.Context(), name, settings.Remote{Provider: remote.Images, URL: url}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if err = s.UseRemote(c); err != nil {
			c.Close()
			t.Fatal(err)
		}
		return c
	}
	a := connect("Home", shared)
	home := s.ActiveForm()
	home.Set("prompt", "only on Home")
	b := connect("Work", other)
	c := connect("Studio", shared)
	if len(s.Models()) != 6 || s.ActiveForm() != home || !s.Connected("home") {
		t.Fatal("adding a connection replaced a model or selection")
	}
	var planned []*jobs.Job
	for i, client := range []*remote.Client{a, b, c} {
		entry := s.Models()[i*2]
		m := s.RemoteModel(entry.Doc.Path)
		if m != client.Models[0] || entry.Name() != client.Name+" · gpt-image-1" {
			t.Fatalf("incorrect routing for %s", client.Name)
		}
		if i > 0 && (s.Form(entry) == home || s.Form(entry).Values["prompt"] == "only on Home") {
			t.Fatal("form crossed accounts")
		}
		values := s.Form(entry).Values.Clone()
		values["prompt"] = "only on " + client.Name
		batch, _, err := jobs.PlanRemote(entry.Doc, values, m)
		if err != nil || len(batch) != 1 || batch[0].Remote != client.Models[0] {
			t.Fatalf("planning job on %s: %v", client.Name, err)
		}
		planned = append(planned, batch...)
	}
	if err := s.UseRemote(a); err == nil || len(s.Connections) != 3 {
		t.Fatal("duplicate client registered")
	}
	legacy := jobs.Record{ManifestPath: a.Models[0].LegacyPath}
	if _, err := s.RecordForm(legacy); err == nil {
		t.Fatal("ambiguous old history resolved to an arbitrary account")
	}
	record := jobs.Record{ManifestPath: c.Models[0].Entry.Doc.Path, Values: map[string]json.RawMessage{"prompt": json.RawMessage(`"saved"`)}}
	if f, err := s.RecordForm(record); err != nil || f.Path != record.ManifestPath || f.Values["prompt"] != "saved" {
		t.Fatalf("replay on named connection: %v", err)
	}

	s.Runner.Current = planned[0]
	s.Runner.Queue = planned[1:2]
	s.Disconnect(a)
	s.Disconnect(b)
	s.Disconnect(c)
	if !slices.Equal(s.Connections, []*remote.Client{a, b}) || s.ActiveForm() != home || len(s.Models()) != 4 {
		t.Fatal("disconnect must protect only queued and running clients")
	}
	if _, err := s.RecordForm(record); err == nil {
		t.Fatal("routed a named record to a different account")
	}
	if f, err := s.RecordForm(legacy); err != nil || f.Path != home.Path {
		t.Fatalf("single legacy match: %v", err)
	}
	s.Runner.Current = nil
	s.Runner.Queue = nil
	s.Disconnect(a)
	if s.Active != b.Models[0].Entry.Doc.Path || s.forms[home.Path] != nil || s.Entry(home.Path) != nil {
		t.Fatal("disconnect left stale selection, model or form")
	}
	a = connect("Home", shared)
	if s.RemoteModel(home.Path) != a.Models[0] {
		t.Fatal("reconnect order changed the remote model identifier")
	}
	s.Disconnect(b)
	s.Disconnect(a)
	if len(s.Models()) != 0 || s.Active != "" {
		t.Fatal("stale models after disconnect")
	}
}
