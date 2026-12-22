package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/xmhrnx/giode/autoupdate"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/xmhrnx/giode/v2"
	"github.com/xmhrnx/giode/v2/system/files"

	"crucible/internal/appinfo"
)

// Download only publishes a verified file to Downloads. Giode resolves the
// native folder and preserves any previous file with the same name.
func (f File) Download(ctx context.Context, app *giode.App, progress func(int64)) (string, error) {
	if autoupdate.Managed() {
		return "", errors.New("updates are managed by your store")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "crucible-update-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	body, err := get(ctx, f.url)
	if err != nil {
		return "", err
	}
	defer body.Close()
	path := filepath.Join(dir, f.Name)
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = f.copyVerified(io.MultiWriter(out, &counter{report: progress}), body)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return files.SaveToDownloads(ctx, app, path, appinfo.Name)
}

// Keep a fast connection from posting a UI callback for every chunk.
type counter struct {
	report func(int64)
	done   int64
	last   time.Time
}

func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.report != nil && time.Since(c.last) >= 100*time.Millisecond {
		c.last = time.Now()
		c.report(c.done)
	}
	return len(p), nil
}

// Verify checks the local copy again before handing it to the OS. The
// user may have changed or replaced it since downloading it.
func (f File) Verify(path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	return f.copyVerified(io.Discard, in)
}

func (f File) copyVerified(dst io.Writer, src io.Reader) error {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, f.Size+1))
	if err != nil {
		return err
	}
	if n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.digest {
		return errors.New("the update failed its size or SHA-256 check. Download it again")
	}
	return nil
}
