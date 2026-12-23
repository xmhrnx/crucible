// Package store is the UI's shared state: the selected manifest, the run
// forms, the image cache and helpers for dialogs and toasts. Everything in
// it is used on the UI goroutine.
package store

// Screen is a top-level page.
type Screen int

// Screens, in sidebar order.
const (
	ScreenRun Screen = iota
	ScreenQueue
	ScreenHistory
	ScreenEditor
	ScreenSettings
	ScreenLogs
	ScreenDownloads
	// ScreenPrompts edits a batch's per-image prompts; it isn't in the
	// sidebar and opens from the image input.
	ScreenPrompts
	ScreenModels
	ScreenWorkflows
)
