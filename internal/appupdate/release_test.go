package appupdate

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testDigest = "sha256:45b04e0cc71b56724c586d9e11c03e69c3b41221f07102923963ea10a7e15d90"

func TestReleaseFiles(t *testing.T) {
	const (
		setup    = "Crucible-1.0.5-amd64-setup.exe"
		portable = "Crucible.exe"
		dmg      = "Crucible-1.0.5-universal.dmg"
		deb      = "crucible_1.0.5-11_amd64.deb"
		rpm      = "crucible-1.0.5-11.x86_64.rpm"
	)
	r := githubRelease{Tag: "v1.0.5"}
	for _, name := range []string{portable, rpm, setup, deb, dmg} {
		r.Assets = append(r.Assets, githubAsset{Name: name, Size: 123, Digest: testDigest})
	}
	for _, tc := range []struct {
		platform string
		portable bool
		want     []string
	}{
		{"windows-amd64", false, []string{setup}},
		{"windows-amd64", true, []string{portable}},
		{"darwin-universal", false, []string{dmg}},
		{"linux-amd64", false, []string{deb, rpm}},
	} {
		got, err := r.selectFiles("0.1.0-dev", "", tc.platform, tc.portable)
		if err != nil || got == nil || len(got.Files) != len(tc.want) {
			t.Fatalf("%s got %+v, %v", tc.platform, got, err)
		}
		for i, name := range tc.want {
			if got.Files[i].Name != name || got.Files[i].url != downloads+"v1.0.5/"+name {
				t.Errorf("wrong %s file: %+v", tc.platform, got.Files[i])
			}
		}
	}
	if _, err := r.selectFiles("1.0.1", "1", "linux-arm64", false); err == nil {
		t.Fatal("offered amd64 to arm64")
	}
}

func TestVersionComparison(t *testing.T) {
	for _, tc := range []struct {
		tag, current, build string
		newer               bool
	}{
		{"v1.0.10", "1.0.9", "1", true},
		{"1.0.9", "1.0.10", "1", false},
		{"v1.0.10", "1.0.10", "1", false},
		{"v1.0.10.7", "1.0.10", "6", true},
		{"v1.0.10.7", "1.0.10", "7", false},
		{"v1.0.10.7", "1.0.11", "1", false},
	} {
		r := githubRelease{Tag: tc.tag, Assets: []githubAsset{{Name: "Crucible.exe", Size: 123, Digest: testDigest}}}
		got, err := r.selectFiles(tc.current, tc.build, "windows-amd64", true)
		if err != nil || (got != nil) != tc.newer {
			t.Errorf("%+v got %+v, %v", tc, got, err)
		}
	}
}

func TestUnusableReleases(t *testing.T) {
	for _, tc := range []struct{ tag, name, digest string }{
		{"v2.0.0-beta", "Crucible.exe", testDigest},
		{"v2.0.0", "../Crucible-2.0.0-amd64-setup.exe", testDigest},
		{"v2.0.0", "Crucible-1.0.0-amd64-setup.exe", testDigest},
		{"v2.0.0", "Crucible-2.0.0-amd64-setup.exe", "sha256:abc"},
		{"v2.0.0", "Crucible-2.0.0-amd64-setup.exe", ""},
		{"v2.0.0", "Crucible.exe", testDigest},
	} {
		r := githubRelease{Tag: tc.tag, Assets: []githubAsset{{Name: tc.name, Size: 123, Digest: tc.digest}}}
		if _, err := r.selectFiles("1.0.0", "1", "windows-amd64", false); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestFetchRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limit" {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprintf(w, `{"tag_name":"v2.0.0","assets":[{"name":"Crucible.exe","size":42,"digest":"%s","browser_download_url":"https://example.org/other"}]}`, testDigest)
	}))
	defer server.Close()
	r, err := fetchRelease(t.Context(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.selectFiles("1.0.0", "1", "windows-amd64", true)
	if err != nil || got == nil || got.Files[0].url != downloads+"v2.0.0/Crucible.exe" {
		t.Fatalf("unexpected release %+v, %v", got, err)
	}
	if _, err := fetchRelease(t.Context(), server.URL+"/limit"); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Errorf("expected rate limit: %v", err)
	}
}
