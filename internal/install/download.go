package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"crucible/internal/enginedir"
)

// download fetches url into the download cache and returns the file. A
// cached file with the right checksum is reused. With sum == "" the file
// isn't checked (GitHub's archives of a commit: the commit fixes their
// content, not their bytes) and always downloaded.
func download(ctx context.Context, url, name, sum string, p *Progress) (string, error) {
	dir := filepath.Join(enginedir.Tools(), "downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, name)
	if sum != "" {
		if got, err := fileSum(dest); err == nil && got == sum {
			return dest, nil
		}
	}
	p.step("Downloading " + name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s: %s", name, resp.Status)
	}
	part := dest + ".part"
	f, err := os.Create(part)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), &countingReader{r: resp.Body, total: resp.ContentLength, p: p})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(part)
		return "", fmt.Errorf("downloading %s: %w", name, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); sum != "" && got != sum {
		os.Remove(part)
		return "", fmt.Errorf("%s failed its checksum (got %s); the download was corrupted or the file changed", name, got)
	}
	if err := os.Rename(part, dest); err != nil {
		return "", err
	}
	return dest, nil
}

type countingReader struct {
	r           io.Reader
	done, total int64
	p           *Progress
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.done += int64(n)
	c.p.bytes(c.done, c.total)
	return n, err
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
