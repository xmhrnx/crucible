// Package engine defines what the worker needs from an inference backend,
// the per-job parameter types and the architecture capability table. It
// has no cgo: only internal/engine/sdcpp may.
package engine

import (
	"context"
	"errors"
	"image"
	"io"
)

// ErrCanceled is returned by Generate when its context ends mid-run.
var ErrCanceled = errors.New("canceled")

// LoadSpec is everything needed to load a model: resolved file lists by
// component role and the load-time options.
type LoadSpec struct {
	Architecture string              `json:"architecture"`
	Files        map[string][]string `json:"files"` // role ("model", "diffusion_model", "vae", "clip_l", …) → files
	Options      Options             `json:"options"`
}

// Callbacks report progress from inside Generate. They're called on the
// backend's goroutine.
type Callbacks struct {
	Loading  func(component string, done, total int64)
	Progress func(step, total int, phase string)
	Preview  func(img *image.RGBA)
	// Video consumes packed RGB24 frames synchronously, while the engine
	// still owns their memory. The reader must not escape this callback.
	Video func(fps int, rgb io.Reader, audio *Soundtrack) error
	// Log receives the engine's log lines (level 0 debug … 4 error).
	Log func(level int, msg string)
}

// Memory is the backend's memory use, when it can tell.
type Memory struct {
	Used, Total uint64
	Known       bool
}

// Backend runs models. sdcpp (stable-diffusion.cpp) is the one
// implementation; the interface leaves room for others such as mlx.
type Backend interface {
	Name() string
	Device() string
	Version() string
	Load(ctx context.Context, spec LoadSpec, cb Callbacks) error
	Unload() error
	Generate(ctx context.Context, p Params, cb Callbacks) ([]*image.RGBA, Timings, error)
	Memory() Memory
	// CanCancel reports whether Generate stops cleanly when its context
	// ends. Without it, cancel means killing the worker.
	CanCancel() bool
}
