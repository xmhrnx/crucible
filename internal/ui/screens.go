package ui

import (
	"crucible/internal/ui/screens/downloads"
	"crucible/internal/ui/screens/editor"
	"crucible/internal/ui/screens/history"
	"crucible/internal/ui/screens/logs"
	"crucible/internal/ui/screens/prompts"
	"crucible/internal/ui/screens/queue"
	"crucible/internal/ui/screens/settings"
	"crucible/internal/ui/screens/wizard"
	"crucible/internal/ui/shell"
	"crucible/internal/ui/store"
)

// addScreens registers the pages besides Create and the wizard.
func addScreens(r *Root) {
	r.wizard = wizard.New(r.s)
	r.dialogs = append(r.dialogs, r.wizard.View())
	r.report = shell.NewImportReport(r.s)
	r.screens[store.ScreenQueue] = queue.New(r.s)
	r.screens[store.ScreenHistory] = history.New(r.s, func() { r.run.Submit(true) })
	r.screens[store.ScreenEditor] = editor.New(r.s, r.newManifest)
	r.screens[store.ScreenSettings] = settings.New(r.s)
	r.screens[store.ScreenLogs] = logs.New(r.s)
	r.screens[store.ScreenDownloads] = downloads.New(r.s)
	r.screens[store.ScreenPrompts] = prompts.New(r.s)
}

// newManifest opens the new-manifest wizard.
func (r *Root) newManifest() { r.wizard.Open() }
