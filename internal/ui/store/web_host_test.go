package store

import (
	"encoding/json"
	"strings"
	"testing"

	"crucible/internal/engine"
	"crucible/internal/jobs"
	"crucible/internal/manifest"
	"crucible/internal/webui"
)

func webTestManifest() *manifest.Manifest {
	m := &manifest.Manifest{Name: "t", Inputs: []manifest.Input{
		{ID: "prompt", Type: manifest.TypeText, Bind: manifest.Bind{"prompt"}},
		{ID: "img", Type: manifest.TypeImage, Bind: manifest.Bind{"init_image"}, Modes: []engine.Mode{engine.ModeSingle, engine.ModeBatch}},
		{ID: "mask", Type: manifest.TypeMask, For: "img", Bind: manifest.Bind{"mask"}},
		{ID: "loras", Type: manifest.TypeLoRAStack, Bind: manifest.Bind{"loras"}},
	}}
	m.Components.LoRAs = []manifest.LoRA{{ID: "style", Path: "loras/style.safetensors"}}
	return m
}

func TestSafeValuesOnlyUseUploads(t *testing.T) {
	m := webTestManifest()
	uploads := map[string]string{"u1": "/tmp/session/web-uploads/u1.png"}
	req := webui.RunRequest{
		Values: map[string]json.RawMessage{
			"prompt": json.RawMessage(`"a cat"`),
			"img":    json.RawMessage(`{"mode":"batch","uploads":["u1"],"paths":["/etc/passwd"],"folder":"/home","per_image":{"u1":{"prompt":"own"}}}`),
			"mask":   json.RawMessage(`""`),
			"loras":  json.RawMessage(`[{"id":"style","strength":0.5,"enabled":true,"path":"/secret.safetensors"},{"name":"x","path":"/other.safetensors","enabled":true}]`),
		},
		Upload: func(id string) (string, bool) { p, ok := uploads[id]; return p, ok },
	}
	raw, err := safeValues(m, req)
	if err != nil {
		t.Fatal(err)
	}
	vals, err := jobs.DecodeValues(m, raw)
	if err != nil {
		t.Fatal(err)
	}
	iv, _ := vals["img"].(jobs.ImageValue)
	if len(iv.Paths) != 1 || iv.Paths[0] != uploads["u1"] || iv.Folder != "" {
		t.Fatalf("image value %+v", iv)
	}
	if iv.PerImage[uploads["u1"]].Prompt != "own" {
		t.Fatalf("per-image prompt lost: %+v", iv.PerImage)
	}
	list, _ := vals["loras"].([]jobs.LoRAValue)
	if len(list) != 1 || list[0].ID != "style" || strings.Contains(list[0].Path, "secret") || list[0].Strength != 0.5 {
		t.Fatalf("loras %+v", list)
	}

	for name, bad := range map[string]string{
		"path as upload": `{"mode":"single","uploads":["/etc/passwd"]}`,
		"unoffered mode": `{"mode":"multi_ref","uploads":["u1"]}`,
	} {
		req.Values["img"] = json.RawMessage(bad)
		if _, err := safeValues(m, req); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	req.Values["img"] = json.RawMessage(`{"mode":"single","uploads":[]}`)
	req.Values["mask"] = json.RawMessage(`"/etc/shadow"`)
	if _, err := safeValues(m, req); err == nil {
		t.Error("a mask path was accepted")
	}
}

func TestEncodeWebValuesDropsLocalFiles(t *testing.T) {
	m := webTestManifest()
	v := jobs.Defaults(m)
	v["img"] = jobs.ImageValue{Mode: engine.ModeBatch, Paths: []string{"/home/me/a.png"}, Folder: "/home/me"}
	v["mask"] = "/tmp/mask.png"
	v["loras"] = []jobs.LoRAValue{{ID: "style", Path: "/models/style.safetensors", Enabled: true}, {Name: "mine", Path: "/home/me/x.safetensors"}}
	out, err := encodeWebValues(m, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, b := range out {
		sb.Write(b)
	}
	all := sb.String()
	if strings.Contains(all, "/home/me") || strings.Contains(all, "/tmp/") || strings.Contains(all, "/models/") {
		t.Fatalf("local paths sent to the browser: %s", all)
	}
	if !strings.Contains(string(out["img"]), `"batch"`) {
		t.Fatalf("image mode lost: %s", out["img"])
	}
}
