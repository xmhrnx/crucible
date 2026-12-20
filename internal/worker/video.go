package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"crucible/internal/engine"
	"crucible/internal/procattr"
)

// encodeMP4 runs inside the worker so encoding never blocks the UI.
// CommandContext stops the encoder on cancellation and Run waits until
// stdin has been fully consumed before the backend releases its frames.
func encodeMP4(ctx context.Context, dir string, w, h, fps int, rgb io.Reader, audio *engine.Soundtrack) (string, error) {
	f, err := os.CreateTemp(dir, "video-*.mp4")
	if err != nil {
		return "", err
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}

	args := []string{"-nostdin", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pixel_format", "rgb24", "-video_size", fmt.Sprintf("%dx%d", w, h),
		"-framerate", strconv.Itoa(fps), "-i", "pipe:0"}
	// Keep the large RGB stream on stdin. A separate short PCM file
	// lets FFmpeg interleave audio on Windows as well as Unix.
	if audio != nil {
		track, err := os.CreateTemp(dir, "soundtrack-*.f32")
		if err != nil {
			_ = os.Remove(path)
			return "", err
		}
		defer os.Remove(track.Name())
		_, err = io.Copy(track, audio.PCM)
		if err = errors.Join(err, track.Close()); err != nil {
			_ = os.Remove(path)
			return "", err
		}
		args = append(args, "-f", "f32le", "-ar", strconv.Itoa(audio.Rate), "-ac", "2", "-i", track.Name(), "-c:a", "aac", "-b:a", "192k", "-af", "apad", "-shortest")
	}
	args = append(args, "-c:v", "libx264",
		"-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", path)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	procattr.Hide(cmd)
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stderr = rgb, &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("encoding MP4 with FFmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return path, nil
}
