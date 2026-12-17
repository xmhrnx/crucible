package appupdate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/xmhrnx/giode/v2"
)

func TestDownload(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("redirecting Giode's Downloads folder uses XDG")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	staging := t.TempDir()
	t.Setenv("TMPDIR", staging)
	const data = "test installer"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/corrupt":
			io.WriteString(w, "fake installer")
		case "/short":
			io.WriteString(w, data[:5])
		case "/long":
			io.WriteString(w, data+"!")
		case "/missing":
			http.NotFound(w, r)
		default:
			io.WriteString(w, data)
		}
	}))
	defer server.Close()
	app := giode.New(giode.Config{})
	f := File{Name: "test.deb", Size: int64(len(data)), digest: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
	for _, route := range []string{"/corrupt", "/short", "/long", "/missing", "/cancel", "/valid"} {
		t.Run(route, func(t *testing.T) {
			f.url = server.URL + route
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var progress int64
			path, err := f.Download(ctx, app, func(n int64) {
				progress = n
				if route == "/cancel" {
					cancel()
				}
			})
			if files, e := os.ReadDir(staging); e != nil || len(files) != 0 {
				t.Fatalf("staging not cleaned: %v, %v", files, e)
			}
			want := filepath.Join(home, "Downloads", "Crucible", f.Name)
			if route != "/valid" {
				if route == "/cancel" && !errors.Is(err, context.Canceled) {
					t.Errorf("expected cancellation: %v", err)
				}
				if _, statErr := os.Stat(want); err == nil || path != "" || !os.IsNotExist(statErr) {
					t.Fatalf("published invalid data: %q, %v", path, err)
				}
				return
			}
			if err != nil || path != want || progress == 0 {
				t.Fatalf("download: %q, %v, %d", path, err, progress)
			}
			if err := f.Verify(path); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("fake installer"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := f.Verify(path); err == nil {
				t.Fatal("accepted a modified installer")
			}
		})
	}
}
