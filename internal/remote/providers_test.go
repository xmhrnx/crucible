package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"crucible/internal/jobs"
	"crucible/internal/settings"
)

func exercise(t *testing.T, m *Model, images ...string) jobs.RemoteResult {
	t.Helper()
	v := m.Defaults.Clone()
	v["prompt"] = "flowers"
	if _, ok := v["text_6"]; ok {
		v["text_6"] = "flowers"
	}
	result, err := m.Generate(t.Context(), jobs.RemoteRequest{Manifest: m.Entry.Doc.Manifest, Dir: t.TempDir(), Values: v, Images: images, Seed: 123}, func(jobs.RemoteProgress) {})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestOpenAICompatibleEndpoints(t *testing.T) {
	img := testImage(t)
	src := file(t, "photo.png", img)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("missing credentials")
		}
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"gpt-image-1"},{"id":"sora-2"},{"id":"text-only"}]}`)
			return
		case "/v1/images/generations":
			var input map[string]string
			if json.NewDecoder(r.Body).Decode(&input) != nil || input["prompt"] != "flowers" || input["size"] != "1024x1024" || input["model"] != "gpt-image-1" {
				t.Errorf("bad inputs %v", input)
			}
		case "/v1/images/edits", "/v1/videos":
			key := "image"
			if r.URL.Path == "/v1/videos" {
				key = "input_reference"
			}
			f, _, err := r.FormFile(key)
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			data, _ := io.ReadAll(f)
			if !bytes.Equal(data, img) || r.FormValue("prompt") != "flowers" {
				t.Error("incorrect edit")
			}
			if key == "input_reference" {
				if r.FormValue("seconds") != "4" {
					t.Error("missing duration")
				}
				fmt.Fprint(w, `{"id":"vid123","status":"in_progress","progress":42}`)
				return
			}
		case "/v1/videos/vid123":
			fmt.Fprint(w, `{"id":"vid123","status":"completed"}`)
			return
		case "/v1/videos/vid123/content":
			w.Write([]byte("0000ftypisom"))
			return
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string][]byte{{"b64_json": img}}})
	}))
	defer server.Close()
	for _, provider := range []string{Images, Videos} {
		c, err := Connect(t.Context(), "", settings.Remote{Provider: provider, URL: server.URL + "/v1/"}, "secret", "")
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if len(c.Models) != 1 {
			t.Fatalf("unexpected models %+v", c.Models)
		}
		m := c.Models[0]
		if provider == Videos {
			result := exercise(t, m, src)
			if !result.Video || len(result.Paths) != 1 {
				t.Fatal(result)
			}
			continue
		}
		for _, result := range []jobs.RemoteResult{exercise(t, m), exercise(t, m, src)} {
			data, err := os.ReadFile(result.Paths[0])
			if err != nil || !bytes.Equal(img, data) || result.Width != 8 {
				t.Fatal("incorrect downloaded image")
			}
		}
	}
}

func TestComfyWorkflow(t *testing.T) {
	img := testImage(t)
	src := file(t, "photo.png", img)
	flow := file(t, "flow.json", []byte(`{
 "3":{"class_type":"KSampler","inputs":{"positive":["6",0],"seed":9}},
 "6":{"class_type":"CLIPTextEncode","inputs":{"text":"sky"}},
 "7":{"class_type":"LoadImage","inputs":{"image":"old.png"}},
 "8":{"class_type":"SaveImage","inputs":{"images":["3",0]}}
 }`))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/queue":
			fmt.Fprint(w, `{"queue_running":[],"queue_pending":[]}`)
		case "/upload/image":
			fmt.Fprint(w, `{"name":"upload.png"}`)
		case "/prompt":
			var body struct{ Prompt graph }
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Prompt["6"].Inputs["text"] != "flowers" || body.Prompt["7"].Inputs["image"] != "upload.png" || body.Prompt["3"].Inputs["seed"] != float64(123) || body.Prompt["8"].Inputs["images"] == nil {
				t.Errorf("workflow %+v", body)
			}
			fmt.Fprint(w, `{"prompt_id":"p1"}`)
		case "/history/p1":
			fmt.Fprint(w, `{"p1":{"outputs":{"8":{"images":[{"filename":"a & b.png","type":"output"}]}}}}`)
		case "/view":
			if r.URL.Query().Get("filename") != "a & b.png" {
				t.Error("invalid query")
			}
			w.Write(img)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c, err := Connect(t.Context(), "", settings.Remote{Provider: Comfy, URL: server.URL}, "", flow)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := exercise(t, c.Models[0], src); got.Height != 6 {
		t.Fatal(got)
	}
}

func TestHostedRequests(t *testing.T) {
	img := testImage(t)
	src := file(t, "ref.png", img)
	for _, provider := range []string{Replicate, Fal} {
		t.Run(provider, func(t *testing.T) {
			auth := "Key test"
			if provider == Replicate {
				auth = "Bearer test"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != auth {
					t.Error("wrong provider authentication")
				}
				switch r.URL.Path {
				case "/models/org/model":
					fmt.Fprint(w, `{"name":"model"}`)
				case "/models/org/model/predictions":
					fmt.Fprint(w, `{"id":"p1","status":"succeeded","output":["https://cdn.example/image.png"]}`)
				case "/org/model/edit":
					fmt.Fprint(w, `{"request_id":"r1"}`)
				case "/org/model/requests/r1/status":
					fmt.Fprint(w, `{"status":"COMPLETED"}`)
				case "/org/model/requests/r1":
					fmt.Fprint(w, `{"images":[{"url":"https://cdn.example/image.png"}]}`)
				default:
					t.Error(r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			id := "org/model"
			if provider == Fal {
				id += "/edit"
			}
			c, err := Connect(t.Context(), "", settings.Remote{Provider: provider, URL: server.URL, Models: id}, "test", "")
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			m := c.Models[0]
			vals := m.Defaults.Clone()
			vals["prompt"] = "a"
			vals["options"] = `{"width":512}`
			in, err := hostedInputs(jobs.RemoteRequest{Values: vals, Images: []string{src}})
			if err != nil || in["width"] != float64(512) || in[vals["image_field"].(string)] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(img) {
				t.Fatalf("%v %v", in, err)
			}
			var links []string
			if provider == Fal {
				links, err = m.fal(t.Context(), in)
			} else {
				links, err = m.replicate(t.Context(), in)
			}
			if err != nil || len(links) != 1 || links[0] != "https://cdn.example/image.png" {
				t.Fatalf("%v %v", links, err)
			}
		})
	}
}

func TestRejectUnsafeEndpoints(t *testing.T) {
	for _, base := range []string{"http://example.org", "https://user:pass@example.org", "https://provider.invalid/?token=bad", "file:///tmp/out"} {
		if _, err := Connect(t.Context(), "", settings.Remote{Provider: Images, URL: base}, "secret", ""); err == nil {
			t.Fatalf("accepted %q", base)
		}
	}
	for _, link := range []string{"https://127.0.0.1/test", "http://example.org/test", "https://192.168.0.1/secret"} {
		if _, err := fetchOutput(context.Background(), link, jobs.RemoteRequest{}, 0); err == nil {
			t.Fatal(link)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"invalid secret"}}`)
	}))
	defer server.Close()
	_, err := Connect(t.Context(), "", settings.Remote{Provider: Images, URL: server.URL}, "secret", "")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unexpected error %v", err)
	}
}
