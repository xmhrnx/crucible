package store

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2/system/open"

	"crucible/internal/jobs"
	"crucible/internal/procattr"
)

// IsVideo reports whether an output is an MP4 clip.
func IsVideo(path string) bool { return strings.EqualFold(filepath.Ext(path), ".mp4") }

// LatestImage skips clips when offering a previous result as image input.
func LatestImage(entries []jobs.HistoryEntry) string {
	for i := len(entries) - 1; i >= 0; i-- {
		if !IsVideo(entries[i].Path) {
			return entries[i].Path
		}
	}
	return ""
}

// PlayVideo opens a clip in the user's preferred media player.
func (s *Store) PlayVideo(path string) {
	if !IsVideo(path) {
		return
	}
	go func() {
		if err := open.With(context.Background(), s.App, path); err != nil {
			s.App.Post(func() { s.Error(err) })
		}
	}()
}

// videoPoster runs on a bounded image cache worker. Decode only the first
// frame, with the same FFmpeg installation used to encode the video.
func videoPoster(path string, side int) (image.Image, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	scale := fmt.Sprintf("scale='min(%d,iw)':'min(%d,ih)':force_original_aspect_ratio=decrease", side, side)
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error",
		"-threads", "1", "-protocol_whitelist", "file", "-f", "mov", "-i", abs,
		"-frames:v", "1", "-filter_threads", "1", "-vf", scale,
		"-threads", "1", "-f", "image2pipe", "-c:v", "png", "pipe:1")
	procattr.Hide(cmd)
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}
