package sdcpp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crucible/internal/engine"
	"crucible/internal/procattr"
)

const audioRate = 32000

type videoInfo struct {
	width, height int
	hasAudio      bool
	files         []string
}

// References can come from a browser. Accept only local media containers,
// never a playlist or an input URL. Bound both decode time and output size.
func readMedia(ctx context.Context, tool, path string, limit int, options ...string) ([]byte, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,webm,avi,ogg,mp3,wav,flac,aac,webp_pipe,gif", "-threads", "2", "-i", abs}
	cmd := exec.CommandContext(ctx, tool, append(args, options...)...)
	procattr.Hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	// A high-resolution RGB clip may be hundreds of MB. Avoid repeated
	// allocation and copying as the pipe fills.
	data := make([]byte, limit+1)
	n, readErr := io.ReadFull(out, data)
	data = data[:n]
	if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
		readErr = nil
	}
	if readErr != nil || len(data) > limit {
		cancel()
	}
	err = cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if len(data) > limit {
		return nil, errors.New("decoded media exceeds expected size")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", tool, err, strings.TrimSpace(stderr.String()))
	}
	return data, nil
}

func probeVideo(ctx context.Context, path string) (videoInfo, error) {
	var info videoInfo
	if stat, err := os.Stat(path); err == nil && stat.IsDir() {
		return probeFolder(path)
	}
	data, err := readMedia(ctx, "ffprobe", path, 1<<20, "-show_entries", "stream=codec_type,width,height:stream_side_data=rotation", "-of", "json")
	if err != nil {
		return info, err
	}
	var meta struct {
		Streams []struct {
			Kind          string `json:"codec_type"`
			Width, Height int
			Side          []struct{ Rotation int } `json:"side_data_list"`
		}
	}
	if err = json.Unmarshal(data, &meta); err != nil {
		return info, err
	}
	for _, s := range meta.Streams {
		if s.Kind == "audio" {
			info.hasAudio = true
		}
		if s.Kind != "video" || info.width > 0 {
			continue
		}
		w, h := s.Width, s.Height
		if w <= 0 || h <= 0 || w > 16384 || h > 16384 || w*h > 64<<20 {
			return info, errors.New("invalid reference dimensions")
		}
		for _, d := range s.Side {
			if d.Rotation%180 != 0 {
				w, h = h, w
			}
		}
		// Match H3's reference pixel budget before copying frames into tensors.
		info.setSize(w, h)
	}
	if info.width == 0 {
		return info, errors.New("missing video stream")
	}
	return info, nil
}

func decodeFrames(ctx context.Context, path string, v videoInfo, frames int) ([]byte, error) {
	size := v.width * v.height * 3
	if len(v.files) > 0 {
		data := make([]byte, 0, size*min(frames, len(v.files)))
		for _, file := range v.files[:min(frames, len(v.files))] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			px, _, _, _, err := imagePixels(file, false, 0, image.Pt(v.width, v.height))
			if err != nil {
				return nil, err
			}
			data = append(data, px...)
		}
		return data, nil
	}
	filter := fmt.Sprintf("fps=%d,scale=%d:%d", engine.H3FPS, v.width, v.height)
	data, err := readMedia(ctx, "ffmpeg", path, size*frames, "-map", "0:v:0", "-frames:v", strconv.Itoa(frames), "-vf", filter, "-pix_fmt", "rgb24", "-threads", "1", "-f", "rawvideo", "pipe:1")
	if err != nil {
		return nil, err
	}
	if len(data)%size != 0 || len(data)/size < 5 {
		return nil, errors.New("need at least five frames at 24 fps")
	}
	return data, nil
}

func decodeAudio(ctx context.Context, path string, frames int) ([]byte, error) {
	samples := (frames*audioRate + engine.H3FPS - 1) / engine.H3FPS
	data, err := readMedia(ctx, "ffmpeg", path, samples*8, "-map", "0:a:0", "-af", fmt.Sprintf("aresample=%d,atrim=end_sample=%d", audioRate, samples), "-ac", "2", "-f", "f32le", "pipe:1")
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data)%8 != 0 {
		return nil, errors.New("expected stereo audio")
	}
	return data, nil
}

func (v *videoInfo) setSize(w, h int) {
	scale := min(1., math.Sqrt(768.*1344/(float64(w)*float64(h))))
	v.width = max(1, int(float64(w)*scale))
	v.height = max(1, int(float64(h)*scale))
}

// os.ReadDir returns filename order. Treat each frame as 1/24 second.
func probeFolder(path string) (videoInfo, error) {
	var v videoInfo
	files, err := os.ReadDir(path)
	if err != nil {
		return v, err
	}
	for _, f := range files {
		if !f.Type().IsRegular() {
			continue
		}
		switch strings.ToLower(filepath.Ext(f.Name())) {
		case ".png", ".jpg", ".jpeg", ".webp":
			v.files = append(v.files, filepath.Join(path, f.Name()))
		}
	}
	if len(v.files) < 5 {
		return v, errors.New("a reference folder needs at least five frames")
	}
	f, err := os.Open(v.files[0])
	if err != nil {
		return v, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return v, err
	}
	v.setSize(cfg.Width, cfg.Height)
	return v, nil
}
