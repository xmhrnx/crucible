// Package worker runs the engine in a child process and talks to it over
// newline-delimited JSON on stdin/stdout. A crash in ggml (abort, out of
// memory) kills only the worker; the UI sees the process exit and offers to
// restart it.
package worker

import (
	"crucible/internal/engine"
)

// ProtocolVersion must match between the UI and the worker; a mismatch is
// a fatal error reported at hello.
const ProtocolVersion = 1

// Request types.
const (
	ReqHello    = "hello"
	ReqLoad     = "load"
	ReqUnload   = "unload"
	ReqGenerate = "generate"
	ReqCancel   = "cancel"
	ReqMemory   = "memory"
	ReqShutdown = "shutdown"
)

// Event types.
const (
	EvReady    = "ready"
	EvLoading  = "loading"
	EvLoaded   = "loaded"
	EvUnloaded = "unloaded"
	EvProgress = "progress"
	EvPreview  = "preview"
	EvResult   = "result"
	EvLog      = "log"
	EvError    = "error"
	EvMemory   = "memory"
	EvCanceled = "canceled"
)

// Request is one line from the UI to the worker.
type Request struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Protocol int              `json:"protocol,omitempty"`
	Load     *engine.LoadSpec `json:"load,omitempty"`
	Params   *engine.Params   `json:"params,omitempty"`
	OutDir   string           `json:"out_dir,omitempty"`
	Target   string           `json:"target,omitempty"` // request id to cancel
}

// Event is one line from the worker to the UI. ID echoes the request it
// belongs to ("" for unsolicited log lines).
type Event struct {
	ID   string `json:"id,omitempty"`
	Type string `json:"type"`

	// ready
	Protocol    int    `json:"protocol,omitempty"`
	Backend     string `json:"backend,omitempty"`
	Device      string `json:"device,omitempty"`
	SDCppCommit string `json:"sdcpp_commit,omitempty"`
	CanCancel   bool   `json:"can_cancel,omitempty"`

	// loading
	Component  string `json:"component,omitempty"`
	BytesDone  int64  `json:"bytes_done,omitempty"`
	BytesTotal int64  `json:"bytes_total,omitempty"`

	// progress
	Step  int    `json:"step,omitempty"`
	Total int    `json:"total,omitempty"`
	Phase string `json:"phase,omitempty"`

	// preview, result
	Path    string          `json:"path,omitempty"`
	Paths   []string        `json:"paths,omitempty"`
	Seed    int64           `json:"seed,omitempty"`
	Timings *engine.Timings `json:"timings,omitempty"`

	// log, error
	Level string `json:"level,omitempty"`
	Msg   string `json:"msg,omitempty"`
	Code  string `json:"code,omitempty"`
	Fatal bool   `json:"fatal,omitempty"`

	// memory
	MemUsed  uint64 `json:"mem_used,omitempty"`
	MemTotal uint64 `json:"mem_total,omitempty"`
	MemKnown bool   `json:"mem_known,omitempty"`
}
