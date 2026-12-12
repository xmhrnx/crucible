package worker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"crucible/internal/procattr"
)

// encodeMP4 runs inside the worker so encoding never blocks the UI.
// CommandContext stops the encoder on cancellation and Run waits until
// stdin has been fully consumed before the backend releases its frames.
func encodeMP4(ctx context.Context, dir string, w, h, fps int, rgb io.Reader) (string, error) {
	f, err := os.CreateTemp(dir, "video-*.mp4")
	if err != nil {
		return "", err
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pixel_format", "rgb24", "-video_size", fmt.Sprintf("%dx%d", w, h),
		"-framerate", strconv.Itoa(fps), "-i", "pipe:0", "-an", "-c:v", "libx264",
		"-preset", "veryfast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", path)
	procattr.Hide(cmd)
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stderr = rgb, &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("encoding MP4 with FFmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return path, nil
}
