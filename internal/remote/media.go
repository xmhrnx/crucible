package remote

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"

	"crucible/internal/jobs"
)

// All results are staged in the job's private temporary directory.
// Never interpret a server-provided name as a local path.
func saveMedia(r jobs.RemoteRequest, src io.Reader, video bool, index int) (jobs.RemoteResult, error) {
	result := jobs.RemoteResult{Video: video, Seed: r.Seed}
	limit := int64(128 << 20)
	if video {
		limit = 4 << 30
	}
	path := filepath.Join(r.Dir, fmt.Sprintf("output-%d", index))
	f, err := os.Create(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(src, limit+1))
	if err != nil {
		return result, err
	}
	if n > limit {
		return result, errors.New("remote output exceeds the file size limit")
	}
	if _, err := f.Seek(0, 0); err != nil {
		return result, err
	}
	if video {
		var head [12]byte
		if _, err := io.ReadFull(f, head[:]); err != nil || string(head[4:8]) != "ftyp" {
			return result, errors.New("expected an MP4 video from the server")
		}
	} else {
		cfg, kind, err := image.DecodeConfig(f)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 64_000_000 {
			return result, errors.New("invalid or oversized remote image")
		}
		result.Width, result.Height = cfg.Width, cfg.Height
		if kind != "png" {
			if _, err := f.Seek(0, 0); err != nil {
				return result, err
			}
			img, _, err := image.Decode(f)
			if err != nil {
				return result, err
			}
			path += ".png"
			out, err := os.Create(path)
			if err != nil {
				return result, err
			}
			err = png.Encode(out, img)
			if closeErr := out.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return result, err
			}
		}
	}
	result.Paths = []string{path}
	return result, nil
}

func (c *Client) download(ctx context.Context, path string, r jobs.RemoteRequest, video bool, index int) (jobs.RemoteResult, error) {
	resp, err := c.do(ctx, "GET", path, nil, "", 0)
	if err != nil {
		return jobs.RemoteResult{}, err
	}
	defer resp.Body.Close()
	return saveMedia(r, resp.Body, video, index)
}
