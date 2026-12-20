package worker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"crucible/internal/engine"
)

// Serve runs the worker loop: requests from r, events to w, until
// shutdown or EOF. Long requests (load, generate) run one at a time on
// their own goroutine so cancel and memory stay responsive.
func Serve(r io.Reader, w io.Writer, b engine.Backend, sdcppCommit string) error {
	s := &server{b: b, out: json.NewEncoder(w), commit: sdcppCommit}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var req Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			s.emit(Event{Type: EvError, Code: "bad_request", Msg: err.Error()})
			continue
		}
		if req.Type == ReqShutdown {
			return s.stop()
		}
		s.handle(req)
	}
	// Stdin closed: the app quit or died. Don't outlive it.
	if err := s.stop(); err != nil {
		return err
	}
	return sc.Err()
}

// ErrStillRunning means work didn't stop within the grace period; the
// caller must end the process without running exit handlers, which could
// wait on the engine's threads.
var ErrStillRunning = errors.New("engine still running after shutdown")

// stopGrace is how long stop waits for running work after cancelling it.
const stopGrace = 3 * time.Second

func (s *server) cancelAll() {
	s.mu.Lock()
	for _, cancel := range s.running {
		cancel()
	}
	s.mu.Unlock()
}

// stop cancels running work and waits briefly for it. The caller exits the
// process right after, which ends anything still running in the engine
// and frees the GPU, so a stuck model load can't outlive the app.
func (s *server) stop() error {
	s.cancelAll()
	done := make(chan struct{})
	go func() {
		s.wait()
		close(done)
	}()
	select {
	case <-done:
		_ = s.b.Unload()
		return nil
	case <-time.After(stopGrace):
		return ErrStillRunning
	}
}

type server struct {
	b      engine.Backend
	commit string

	outMu sync.Mutex
	out   *json.Encoder
	send  func(Event)

	mu      sync.Mutex
	running map[string]context.CancelFunc
	busy    sync.WaitGroup
	serial  sync.Mutex
}

func (s *server) emit(e Event) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if s.send != nil {
		s.send(e)
		return
	}
	_ = s.out.Encode(e)
}

func (s *server) logf(id, level, format string, args ...any) {
	s.emit(Event{ID: id, Type: EvLog, Level: level, Msg: fmt.Sprintf(format, args...)})
}

func (s *server) wait() { s.busy.Wait() }

func (s *server) handle(req Request) {
	switch req.Type {
	case ReqHello:
		if req.Protocol != ProtocolVersion {
			s.emit(Event{ID: req.ID, Type: EvError, Code: "protocol_mismatch", Fatal: true,
				Msg: fmt.Sprintf("UI speaks protocol %d, worker speaks %d", req.Protocol, ProtocolVersion)})
			return
		}
		s.emit(Event{ID: req.ID, Type: EvReady, Protocol: ProtocolVersion, Backend: s.b.Name(),
			Device: s.b.Device(), SDCppCommit: s.commit, CanCancel: s.b.CanCancel()})
	case ReqMemory:
		m := s.b.Memory()
		s.emit(Event{ID: req.ID, Type: EvMemory, MemUsed: m.Used, MemTotal: m.Total, MemKnown: m.Known})
	case ReqCancel:
		s.mu.Lock()
		cancel := s.running[req.Target]
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	case ReqUnload:
		s.async(req, func(ctx context.Context) {
			if err := s.b.Unload(); err != nil {
				s.emit(Event{ID: req.ID, Type: EvError, Code: "unload", Msg: err.Error()})
				return
			}
			s.emit(Event{ID: req.ID, Type: EvUnloaded})
		})
	case ReqLoad:
		s.async(req, func(ctx context.Context) { s.load(ctx, req) })
	case ReqGenerate:
		s.async(req, func(ctx context.Context) { s.generate(ctx, req) })
	default:
		s.emit(Event{ID: req.ID, Type: EvError, Code: "bad_request", Msg: "unknown request " + req.Type})
	}
}

func (s *server) async(req Request, fn func(ctx context.Context)) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.running == nil {
		s.running = map[string]context.CancelFunc{}
	}
	s.running[req.ID] = cancel
	s.mu.Unlock()
	s.busy.Go(func() {
		s.serial.Lock()
		defer s.serial.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.running, req.ID)
			s.mu.Unlock()
			cancel()
		}()
		fn(ctx)
	})
}

var levels = []string{"debug", "verbose", "info", "warn", "error"}

// engineLog forwards the engine's log lines; debug lines are dropped.
func (s *server) engineLog(id string) func(level int, msg string) {
	return func(level int, msg string) {
		if level < 1 || msg == "" {
			return
		}
		name := "info"
		if level < len(levels) {
			name = levels[level]
		}
		s.emit(Event{ID: id, Type: EvLog, Level: name, Msg: msg})
	}
}

func (s *server) load(ctx context.Context, req Request) {
	if req.Load == nil {
		s.emit(Event{ID: req.ID, Type: EvError, Code: "bad_request", Msg: "load without spec"})
		return
	}
	s.logf(req.ID, "info", "loading %s model", req.Load.Architecture)
	err := s.b.Load(ctx, *req.Load, engine.Callbacks{
		Log: s.engineLog(req.ID),
		Loading: func(component string, done, total int64) {
			s.emit(Event{ID: req.ID, Type: EvLoading, Component: component, BytesDone: done, BytesTotal: total})
		},
	})
	if err != nil {
		s.emit(Event{ID: req.ID, Type: EvError, Code: "load", Msg: err.Error()})
		return
	}
	s.emit(Event{ID: req.ID, Type: EvLoaded})
}

func (s *server) generate(ctx context.Context, req Request) {
	if req.Params == nil {
		s.emit(Event{ID: req.ID, Type: EvError, Code: "bad_request", Msg: "generate without params"})
		return
	}
	if err := os.MkdirAll(req.OutDir, 0o755); err != nil {
		s.emit(Event{ID: req.ID, Type: EvError, Code: "io", Msg: err.Error()})
		return
	}
	var videoPath string
	if req.Params.VideoFrames > 0 {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			s.emit(Event{ID: req.ID, Type: EvError, Code: "video", Msg: "Video output requires FFmpeg with libx264 on PATH"})
			return
		}
	}
	preview := 0
	imgs, timings, err := s.b.Generate(ctx, *req.Params, engine.Callbacks{
		Log: s.engineLog(req.ID),
		Loading: func(component string, done, total int64) {
			s.emit(Event{ID: req.ID, Type: EvLoading, Component: component, BytesDone: done, BytesTotal: total})
		},
		Progress: func(step, total int, phase string) {
			s.emit(Event{ID: req.ID, Type: EvProgress, Step: step, Total: total, Phase: phase})
		},
		Video: func(fps int, rgb io.Reader, audio *engine.Soundtrack) error {
			var err error
			videoPath, err = encodeMP4(ctx, req.OutDir, req.Params.Width, req.Params.Height, fps, rgb, audio)
			return err
		},
		Preview: func(img *image.RGBA) {
			preview++
			p := filepath.Join(req.OutDir, fmt.Sprintf("%s-preview-%d.png", req.ID, preview%2))
			if err := writePNG(p, img); err == nil {
				s.emit(Event{ID: req.ID, Type: EvPreview, Path: p})
			}
		},
	})
	if err != nil && videoPath != "" {
		_ = os.Remove(videoPath)
	}
	if errors.Is(err, engine.ErrCanceled) {
		s.emit(Event{ID: req.ID, Type: EvCanceled})
		return
	}
	if err != nil {
		s.emit(Event{ID: req.ID, Type: EvError, Code: "generate", Msg: err.Error()})
		return
	}
	if req.Params.VideoFrames > 0 {
		if videoPath == "" {
			s.emit(Event{ID: req.ID, Type: EvError, Code: "video", Msg: "engine returned no video"})
			return
		}
		s.emit(Event{ID: req.ID, Type: EvResult, Paths: []string{videoPath}, Seed: req.Params.Seed, Timings: &timings})
		return
	}
	paths := make([]string, 0, len(imgs))
	for i, img := range imgs {
		p := filepath.Join(req.OutDir, fmt.Sprintf("%s-%d.png", req.ID, i))
		if err := writePNG(p, img); err != nil {
			s.emit(Event{ID: req.ID, Type: EvError, Code: "io", Msg: err.Error()})
			return
		}
		paths = append(paths, p)
	}
	s.emit(Event{ID: req.ID, Type: EvResult, Paths: paths, Seed: req.Params.Seed, Timings: &timings})
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
