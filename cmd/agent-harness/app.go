package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	agentloop "github.com/BA-CalderonMorales/agent-harness/internal/agent/loop"
	"github.com/BA-CalderonMorales/agent-harness/internal/agent/usage"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/audit"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config/secure"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/hardware"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/projects"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/skills"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/state"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/approval"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/commands"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/git"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/services/mcp"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
)

// App holds the application state and coordinates all components.
type App struct {
	config         *config.LayeredConfig
	secureConfig   *secure.SecureConfig
	session        *state.Session
	sessionManager *state.SessionManager
	costTracker    *usage.CostTracker
	cmdRegistry    *commands.SlashRegistry
	toolRegistry   *tools.ToolRegistry
	client         llm.Client
	loop           *agentloop.Loop
	gitContext     *git.Context
	cwd            string
	tuiApp         *tui.App
	activeTUI      atomic.Pointer[tui.App]
	executionMode  approval.ExecutionMode
	agentMode      agentMode
	mcpManager     *mcp.Manager
	auditLogger    *audit.Logger
	projectsStore  *projects.Store
	planMode       bool

	approvalMu sync.Mutex

	// approvedCommands holds exact commands approved via "Approve All"
	// this session: the same command never asks again. Session-scoped by
	// design — trust must die with the process.
	approvedCommands map[string]bool

	// sessionAutoApproved approves all subsequent commands for the active
	// session in memory only (never persisted to settings.json).
	sessionAutoApproved bool

	// bootNotice carries a credential/config problem discovered before
	// the TUI exists; run() surfaces it once the TUI is up.
	bootNotice string

	// modelResetNote records a boot-time model/provider mismatch fix
	// (a stranded model reset to the provider's default) so the notice
	// reaches the transcript once the TUI is up.
	modelResetNote string

	// Cached skills registry invalidated whenever skill directory mtimes change.
	skillsMu         sync.Mutex
	skillsCache      *skills.Registry
	skillsCacheStamp string
}

// newApp creates and initializes a App instance.
func newApp() (*App, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, errf("failed to get current directory: %w", err)
	}

	// Legacy storage moves into the XDG homes before anything reads a
	// path: the config loader, credential store, and session manager
	// all resolve their locations from here on. A credential store
	// written before the store followed the config home is relocated
	// into the selected profile so keys already entered survive.
	storageNotice := strings.TrimSpace(config.MigrateLegacyHome() + "\n" + secure.AdoptLegacyCredentialStore())

	app := &App{cwd: cwd, approvedCommands: make(map[string]bool)}

	// Initialize audit logging (non-fatal if it fails)
	if logger, err := audit.NewLogger(); err == nil {
		app.auditLogger = logger
	}

	if err := app.initConfig(); err != nil {
		return nil, err
	}

	if err := app.initSession(); err != nil {
		return nil, err
	}
	if storageNotice != "" {
		app.bootNotice = strings.TrimSpace(storageNotice + "\n" + app.bootNotice)
	}

	// Git context is collected after the TUI starts (see run) so a slow
	// filesystem never blocks the first paint.
	app.initTools()
	app.initCommands()

	// A provider switch (env override, saved config) can strand a model
	// from the previous provider — the mode line once read
	// "glm-5p3-flash · local". Reset to the provider's default and say
	// so in the transcript.
	app.client = llm.NewHTTPClientWithBaseURLTimeout(app.config.Provider, app.config.APIKey, app.config.EndpointURL, app.config.HTTPTimeout)
	if previous, reset := app.ensureModelFitsProvider(app.config, app.session.Model); reset {
		app.session.Model = app.config.Model
		app.modelResetNote = sprintf("Model %s is not a %s model — switched to %s", previous, app.config.Provider, app.config.Model)
	}
	applyCatalogContext(app.config, app.session.Model)
	app.loop = app.newConfiguredLoop()

	return app, nil
}

// run starts the TUI mode.
func (app *App) run() error {
	tuiApp := tui.NewApp()
	app.tuiApp = tuiApp
	app.activeTUI.Store(tuiApp)
	defer app.activeTUI.Store(nil)

	// Boot theme: an empty value is the shipped default palette. Stored
	// under the "theme" settings key via the Settings tab or /theme.
	if app.config.Theme != "" {
		tuiApp.ApplyTheme(app.config.Theme)
	}
	if app.modelResetNote != "" {
		diag.Info("model.reset", app.modelResetNote)
		tuiApp.AddMessage("system", app.modelResetNote)
	}

	// Re-register slash commands that need TUI integration
	app.initCommandsForTUI(tuiApp)

	// Set up handlers
	tuiApp.SetUserSubmitHandler(func(text string, ta *tui.App) {
		app.handleUserSubmit(text, ta)
	})
	tuiApp.SetUserCommandHandler(func(cmd string, ta *tui.App) {
		app.handleUserCommand(cmd, ta)
	})
	tuiApp.SetHomeDelegate(&tuiHomeDelegate{app: app, tuiApp: tuiApp})
	tuiApp.SetProjectsDelegate(&tuiProjectsDelegate{app: app, tuiApp: tuiApp})
	tuiApp.RefreshProjects(app.buildProjectEntries())
	tuiApp.SetSessionsDelegate(&tuiSessionsDelegate{app: app, tuiApp: tuiApp})
	tuiApp.SetExportPickHandler(func(id string) {
		(&tuiSessionsDelegate{app: app, tuiApp: tuiApp}).OnSessionExport(id)
	})
	tuiApp.SetSettingsDelegate(&tuiSettingsDelegate{app: app, tuiApp: tuiApp})
	tuiApp.SetChatDelegate(&tuiChatDelegate{app: app, tuiApp: tuiApp})
	tuiApp.SetLoginHandler(func(provider, apiKey, model string, ta *tui.App) {
		app.completeLogin(provider, apiKey, model, ta)
	})
	tuiApp.SetLoginModelsProvider(app.wizardModels)
	tuiApp.SetProviderPickHandler(func(provider string, ta *tui.App) {
		app.pickProvider(provider, ta)
	})
	tuiApp.SetGitContextHandler(func(ctx *git.Context, ta *tui.App) {
		app.gitContext = ctx
		ta.SetProjectInfo(app.getProjectInfo())
	})
	tuiApp.SetModelContextHandler(func(provider, model string, contextLength int) {
		app.applyDiscoveredModelContext(tuiApp, provider, model, contextLength)
	})

	// Initial data
	tuiApp.SetChatMessages(app.session.Messages)
	if len(app.session.Messages) > 0 {
		tuiApp.AddMessage("system", app.buildWelcomeMessage())
	}
	tuiApp.RefreshSessions(app.getSessionInfos())
	tuiApp.SetSettings(app.getSettings())
	tuiApp.SetMachineHint(config.MachineHint())
	tuiApp.SetHomeTagline(app.config.Tagline)
	tuiApp.SetModels(app.getModelItems())
	tuiApp.SetChatModel(app.session.Model)
	tuiApp.SetChatPersona(app.session.Persona)
	tuiApp.SetRuntimeContext(app.config.Provider, app.config.Effort, app.cwd)
	hw := hardware.Detect()
	fit := hardware.EvaluateModelFit(hw, app.config.Provider, app.session.Model)
	tuiApp.SetHardwareInfo(hw.Summary(), fit.Badge)
	// Reduced motion is a setting, not a preference of the moment: it
	// has to reach the interface before the first frame is drawn.
	tuiApp.SetReducedMotion(app.config.ReducedMotion)
	app.applyLabs(tuiApp)
	tuiApp.SetAgentMode(string(app.agentMode))
	tuiApp.SetAgentModeChangedHandler(func(mode string) {
		app.applyAgentMode(agentMode(mode))
		tuiApp.ShowStatus(agentModeDescription(agentMode(mode)), "info")
	})
	if app.config.Effort == "" {
		app.config.Effort = config.DefaultEffort
	}
	tuiApp.SetProjectInfo(app.getProjectInfo())
	tuiApp.SetHomeStatus(app.session.Model, app.config.PermissionMode.String(), app.session.Persona, app.session.EstimateTokens())
	app.refreshTelemetry(tuiApp)
	tuiApp.SetCommandCompletions(app.cmdRegistry.GetCompletions())
	tuiApp.SetCommandDescriptions(app.cmdRegistry.GetCompletionDescriptions())
	tuiApp.SetCommands(app.cmdRegistry.GetCommandInfos())

	// Surface boot-time credential/config problems in the TUI (durable
	// system message + misconfigured readiness), then start the probe.
	if app.bootNotice != "" {
		tuiApp.Send(tui.ProviderReadinessMsg{Readiness: 4, Message: app.bootNotice})
	}
	prober := llm.NewHTTPProber(app.config.Provider, app.config.APIKey, app.config.EndpointURL)
	prober.Model = app.session.Model
	tuiApp.StartProviderProbe(prober)

	// The first paint must not wait on /models, but the context bar and
	// compaction budget cannot stay stale either. Discover the active
	// model's real window in the background and land it on the event
	// loop; the handler rejects a result if the provider or model moved
	// first. Discovery is cached per endpoint, so a login that already
	// fetched the list costs nothing.
	if discovery, ok := app.discoveryClient(); ok && app.session != nil && app.session.Model != "" {
		provider, model := app.config.Provider, app.session.Model
		go func() {
			infos, err := discovery.ListModelsDetailed()
			if err != nil {
				return
			}
			for _, info := range infos {
				if info.ID == model && info.ContextLength > 0 {
					tuiApp.Send(tui.ModelContextMsg{Provider: provider, Model: model, ContextLength: info.ContextLength})
					return
				}
			}
		}()
	}

	// Storage the user can see is storage the user can manage.
	app.reportStorageFootprint(tuiApp)

	// Collect git context off the boot path; the dashboard and welcome
	// fill in when the GitContextMsg lands on the event loop.
	go func() {
		ctx, _ := git.GetContext()
		tuiApp.Send(tui.GitContextMsg{Context: ctx})
	}()

	return tui.Run(tuiApp)
}

// sprintf is a helper for fmt.Sprintf
func sprintf(format string, args ...interface{}) string {
	return fmt.Sprintf(format, args...)
}

// errf is a helper for fmt.Errorf
func errf(format string, args ...interface{}) error {
	return fmt.Errorf(format, args...)
}
