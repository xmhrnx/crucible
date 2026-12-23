// Package webui serves Crucible to browsers on other devices: a JSON API
// over the app's models, queue and history, live updates as server-sent
// events, and the single-page app that uses them.
//
// Everything that touches the app's state runs on the UI goroutine
// through the Host, which the server calls via Post. Files are never
// named by path: the server hands out opaque ids for the outputs,
// previews and uploads it shows, and serves only those.
package webui

import "encoding/json"

// Host is the app side of the server. Every method runs on the UI
// goroutine.
type Host interface {
	// State is the queue, the engine and the model list.
	State(f Files) State
	// Model is one model's form.
	Model(id string) (ModelDetail, error)
	// Preset is a model's form values after applying a preset.
	Preset(id, name string) (map[string]json.RawMessage, error)
	// Run plans jobs from a form and queues them.
	Run(req RunRequest) (RunResult, error)
	// Cancel stops a running job or drops a queued one.
	Cancel(jobID string) error
	// History is a page of outputs, newest first; model "" lists all.
	History(f Files, model string, offset, limit int) HistoryPage
	// ValidateOutputs checks membership before using a batch of opaque file IDs.
	ValidateOutputs(paths []string) error
	// DeleteOutputs removes only completed history outputs.
	DeleteOutputs(paths []string) error
	// Settings is a history output's model and form values.
	Settings(path string) (OutputSettings, error)
}

// Files names files for the browser. A path given to URL becomes
// servable; nothing else is.
type Files interface {
	URL(path string) string
}

// State is what the browser shows besides the form and the gallery.
type State struct {
	HistoryRevision uint64    `json:"history_revision"`
	Version         string    `json:"version"`
	Engine          Engine    `json:"engine"`
	Paused          bool      `json:"paused"`
	Current         *JobView  `json:"current,omitempty"`
	Queue           []JobView `json:"queue"`
	Recent          []JobView `json:"recent"`
	Models          []Model   `json:"models"`
	// Active is the model selected in the app.
	Active string `json:"active,omitempty"`
}

// Engine is the worker's state.
type Engine struct {
	State   string `json:"state"` // stopped | starting | ready | crashed
	Backend string `json:"backend,omitempty"`
	Device  string `json:"device,omitempty"`
	Loaded  string `json:"loaded,omitempty"`
	Loading bool   `json:"loading,omitempty"`
	Notice  string `json:"notice,omitempty"`
	Crash   string `json:"crash,omitempty"`
}

// JobView is a job as the browser shows it.
type JobView struct {
	ID         string   `json:"id"`
	Model      string   `json:"model"`
	ModelID    string   `json:"model_id"`
	Status     string   `json:"status"`
	Phase      string   `json:"phase,omitempty"`
	Activity   string   `json:"activity,omitempty"`
	Step       int      `json:"step,omitempty"`
	Total      int      `json:"total,omitempty"`
	Fraction   float64  `json:"fraction"`
	ETA        float64  `json:"eta,omitempty"`     // seconds
	Elapsed    float64  `json:"elapsed,omitempty"` // seconds
	Prompt     string   `json:"prompt,omitempty"`
	Input      string   `json:"input,omitempty"`
	Preview    string   `json:"preview,omitempty"`
	Outputs    []string `json:"outputs,omitempty"`
	Error      string   `json:"error,omitempty"`
	GroupIndex int      `json:"group_index,omitempty"`
	GroupSize  int      `json:"group_size,omitempty"`
	Cancelling bool     `json:"cancelling,omitempty"`
}

// Model is a manifest in the model list.
type Model struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Architecture string `json:"architecture,omitempty"`
	Description  string `json:"description,omitempty"`
	// Problem is why the model can't run yet ("" when it can).
	Problem string `json:"problem,omitempty"`
}

// ModelDetail is a model's form.
type ModelDetail struct {
	Model
	Fields  []Field                    `json:"fields"`
	Values  map[string]json.RawMessage `json:"values"`
	Presets []string                   `json:"presets,omitempty"`
}

// Field is one form input.
type Field struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Bind        string         `json:"bind,omitempty"`
	Label       string         `json:"label"`
	Help        string         `json:"help,omitempty"`
	Advanced    bool           `json:"advanced,omitempty"`
	Required    bool           `json:"required,omitempty"`
	VisibleIf   map[string]any `json:"visible_if,omitempty"`
	Min         *float64       `json:"min,omitempty"`
	Max         *float64       `json:"max,omitempty"`
	Step        float64        `json:"step,omitempty"`
	Multiline   bool           `json:"multiline,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
	Options     []Option       `json:"options,omitempty"`
	SeedModes   []string       `json:"seed_modes,omitempty"`
	Modes       []string       `json:"modes,omitempty"`
	MaxRefs     int            `json:"max_refs,omitempty"`
	For         string         `json:"for,omitempty"`
	MultipleOf  int            `json:"multiple_of,omitempty"`
	LoRAs       []LoRAOption   `json:"loras,omitempty"`
	Strength    *Range         `json:"strength,omitempty"`
}

// Option is an enum choice.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// LoRAOption is a LoRA the manifest offers.
type LoRAOption struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Strength float64  `json:"strength"`
	Triggers []string `json:"triggers,omitempty"`
	Notes    string   `json:"notes,omitempty"`
}

// Range is a slider range.
type Range struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Step float64 `json:"step,omitempty"`
}

// RunRequest is a submitted form. Image and mask values name uploads by
// id; Upload turns an id into a file on this computer.
type RunRequest struct {
	Model  string                     `json:"model"`
	Values map[string]json.RawMessage `json:"values"`
	// Now puts the jobs at the front of the queue.
	Now    bool                           `json:"now"`
	Upload func(id string) (string, bool) `json:"-"`
}

// RunResult says what was queued.
type RunResult struct {
	Jobs    []string `json:"jobs"`
	Skipped int      `json:"skipped,omitempty"`
}

// HistoryPage is a page of outputs.
type HistoryPage struct {
	Items []HistoryItem `json:"items"`
	Total int           `json:"total"`
}

// HistoryItem is one output.
type HistoryItem struct {
	ID       string  `json:"id"` // the file id, for Settings
	Image    string  `json:"image"`
	Model    string  `json:"model"`
	ModelID  string  `json:"model_id"`
	Prompt   string  `json:"prompt,omitempty"`
	Seed     int64   `json:"seed"`
	Width    int     `json:"width,omitempty"`
	Height   int     `json:"height,omitempty"`
	Created  string  `json:"created"`
	Duration float64 `json:"duration,omitempty"` // seconds
}

// OutputSettings is what made an output, to load into the form.
type OutputSettings struct {
	Model  string                     `json:"model"`
	Values map[string]json.RawMessage `json:"values"`
}
