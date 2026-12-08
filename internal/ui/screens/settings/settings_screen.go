package settings

import (
	"os"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/engine/mlxenv"
	"crucible/internal/enginedir"
	"crucible/internal/jobs"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/worker"
)

// Screen is the Settings screen.
type Screen struct {
	s         *store.Store
	scroll    *giode.ScrollElement
	output    *giode.ButtonElement
	beside    *giode.SwitchElement
	addFolder *giode.ButtonElement
	themeSeg  *giode.SegmentedElement
	threads   *giode.NumberInputElement
	keepAlive *giode.SwitchElement
	idle      *giode.SelectElement
	mcp       *giode.SwitchElement
	restart   *giode.ButtonElement
	engines   []*engineRow
	downloads *downloadsSection
	web       *webSection
	enginesAt *giode.ButtonElement
}

// New builds the screen.
func New(s *store.Store) *Screen {
	sc := &Screen{s: s}
	cfg := s.Settings
	sc.output = components.NewButton(components.ButtonSecondary, "Change…", "folder-open", func() {
		s.PickFolder("Where should outputs go?", func(p string) {
			cfg.OutputFolder = p
			s.SaveSettings()
		})
	})
	sc.beside = giode.Input.Switch("").OnChange(func(on bool) {
		cfg.SaveNextToInput = on
		s.SaveSettings()
	})
	sc.beside.SetChecked(cfg.SaveNextToInput)
	sc.addFolder = components.NewButton(components.ButtonSecondary, "Add folder", "plus", func() {
		s.PickFolder("Folder with manifest files", func(p string) {
			cfg.ManifestFolders = append(cfg.ManifestFolders, p)
			s.SaveSettings()
			s.ReloadLibrary()
		})
	})
	sc.themeSeg = giode.Input.Segmented("Dark", "Light").Icons(theme.Icon("moon", 14, ""), theme.Icon("sun", 14, "")).
		OnChange(func(i int) {
			cfg.Theme = []string{"dark", "light"}[i]
			theme.SetMode(cfg.Theme)
			s.SaveSettings()
		})
	sc.themeSeg.Styles(giode.Styles{Width: 220, Background: theme.Sunken, BorderColor: theme.Raised, Color: theme.Text})
	if cfg.Theme == "light" {
		sc.themeSeg.SetSelected(1)
	}
	sc.threads = giode.Input.Number(float64(cfg.Threads), theme.Field().With(giode.Styles{Width: 160})).Decimals(0).Range(0, 256).Step(1).
		OnChange(func(v float64) {
			cfg.Threads = int(v)
			s.SaveSettings()
		})
	sc.keepAlive = giode.Input.Switch("").OnChange(func(on bool) {
		cfg.KeepWorkerAlive = on
		s.SaveSettings()
	})
	sc.keepAlive.SetChecked(cfg.KeepWorkerAlive)
	sc.idle = newIdleSelect(s)
	sc.mcp = giode.Input.Switch("").OnChange(func(on bool) {
		cfg.MCP = on
		s.SaveSettings()
		s.Toast(giode.ToastInfo, "Restart Crucible to %s the MCP server", map[bool]string{true: "start", false: "stop"}[on])
	})
	sc.mcp.SetChecked(cfg.MCP)
	sc.restart = components.NewButton(components.ButtonOutline, "Restart worker", "refresh", s.Runner.RestartWorker)
	sc.downloads = newDownloadsSection(s)
	sc.web = newWebSection(s)
	sc.engines = []*engineRow{newEngineRow(s, store.EngineSDCpp), newEngineRow(s, store.EngineTorch)}
	if mlxenv.Supported() {
		sc.engines = append(sc.engines, newEngineRow(s, store.EngineMLX))
	}
	sc.enginesAt = components.NewButton(components.ButtonGhost, "Open folder", "folder-open", func() {
		if err := os.MkdirAll(enginedir.Root(), 0o755); err != nil {
			s.Error(err)
			return
		}
		s.Error(store.OpenFolder(enginedir.Root()))
	})
	sc.scroll = giode.Scroll(sc.content, giode.Styles{ScrollBar: theme.ScrollBar()})
	return sc
}

func (sc *Screen) content() giode.Element {
	s, cfg, r := sc.s, sc.s.Settings, sc.s.Runner
	threads := "Threads for CPU work; 0 uses one per physical core."
	return giode.Stack(giode.Styles{Width: -1, Gap: theme.Gap4, MaxWidth: 860, Padding: giode.Inset{Right: 24, Bottom: 24, Left: 24}},
		components.Section("Output", nil,
			settingRow("Default output folder", cfg.OutputFolder, giode.Row(giode.Styles{Gap: 8},
				components.TextLink("settings", "revealout", "Open", func() { s.OpenOutputFolder(nil) }), sc.output)),
			settingRow("Save next to the input image", "Results of jobs with an input image go in that image's folder, named after it; text-to-image jobs and images from a browser still use the folder above.", sc.beside),
		),
		components.Section("Manifest folders", sc.addFolder,
			giode.Text("Every .json manifest in these folders appears in the sidebar. A manifests folder next to the app is used in portable mode.", theme.Caption()),
			folderList(s, func(i int) {
				giode.AfterLayout(func() {
					cfg.ManifestFolders = append(cfg.ManifestFolders[:i], cfg.ManifestFolders[i+1:]...)
					s.SaveSettings()
					s.ReloadLibrary()
				})
			}),
		),
		sc.downloads.View(),
		components.Section("Appearance", nil, settingRow("Theme", "Dark suits judging images; light is easier in bright rooms.", sc.themeSeg)),
		components.Section("Engines", sc.enginesAt, sc.engineViews()...),
		components.Section("Worker", sc.restart,
			settingRow("CPU threads", threads, sc.threads),
			settingRow("Keep the worker running", "Start the engine with the app and keep it between runs, so the first job starts sooner.", sc.keepAlive),
			settingRow("Unload when idle", "Free the model's memory after this long without a job; the engine process stops too unless it's kept running above. The next job loads it again.", sc.idle),
		),
		sc.web.View(),
		components.Section("Automation", nil,
			settingRow("MCP server", sc.mcpStatus(), sc.mcp),
		),
		components.Section("About", nil,
			components.KVRow("App version", jobs.AppVersion),
			components.KVRow("Worker protocol", itoa(worker.ProtocolVersion)),
			components.KVRow("Backend", or(r.Backend, "not started")+" · "+or(r.Device, "—")),
			components.KVRow("sd.cpp commit", or(r.Commit, "—")),
		),
	)
}

// View lays the screen out.
func (sc *Screen) View() giode.Element {
	return giode.Stack(giode.Styles{Width: -1, Height: -1},
		components.ScreenHeader("Settings", "Saved automatically"),
		giode.Box(giode.Styles{FlexGrow: 1, Width: -1}, sc.scroll))
}

func (sc *Screen) engineViews() []giode.Element {
	out := make([]giode.Element, len(sc.engines))
	for i, e := range sc.engines {
		out[i] = e.View()
	}
	return out
}

// mcpStatus says where agents reach the app, or why they can't.
func (sc *Screen) mcpStatus() string {
	if addr := sc.s.App.MCPAddress(); addr != "" {
		return "AI agents such as Claude Code can see and drive the app at http://" + addr + "/mcp (this computer only). Changes apply on restart."
	}
	if sc.s.Settings.MCP {
		return "On at the next start: agents connect to http://127.0.0.1:7600/mcp (this computer only)."
	}
	return "Off. Turn it on to let AI agents such as Claude Code see and drive the app; applies on restart."
}
