package main

import (
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/agent/usage"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config/secure"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/persona"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/state"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/cli"
)

// initConfig loads configuration from all sources.
func (app *App) initConfig() error {
	loader := config.NewLayeredLoader(app.cwd)
	layeredConfig, err := loader.Load()
	if err != nil {
		return errf("failed to load configuration: %w", err)
	}
	app.config = layeredConfig
	if app.config.Effort == "" {
		app.config.Effort = config.DefaultEffort
	}
	workspacePath, err := resolveWorkspacePath(app.cwd, app.config.WorkspacePath)
	if err != nil {
		return errf("invalid workspace_path: %w", err)
	}
	app.cwd = workspacePath
	app.syncGranularPermissions()

	// Resolve secret references (secret://env|file|cmd:...) before the
	// credential flows run, so env vars, the config file, and the secure
	// store all see the concrete key. A broken reference must not leak a
	// literal into a request: fail the resolution loudly and boot
	// misconfigured with a pointer to /login.
	resolvedKey, err := secure.ResolveSecret(app.config.APIKey)
	if err != nil {
		app.bootNotice = sprintf("Failed to resolve api_key secret reference: %v. Fix agent-harness.yml or run /login.", err)
		app.config.APIKey = ""
	} else {
		app.config.APIKey = resolvedKey
	}

	credManager := secure.NewCredentialManager()
	if err := app.loadCredentials(credManager); err != nil {
		return err
	}

	return nil
}
func (app *App) initSession() error {
	// An explicit SessionDir (config or env) pins the whole root;
	// otherwise sessions scope themselves to this project.
	var sessionManager *state.SessionManager
	var err error
	if app.config.SessionDir != "" {
		sessionManager, err = state.NewSessionManagerWithDir(app.config.SessionDir)
	} else {
		sessionManager, err = state.NewSessionManagerForProject(app.cwd)
	}
	if err != nil {
		return errf("failed to initialize session manager: %w", err)
	}
	app.sessionManager = sessionManager

	model := app.config.Model
	if model == "" {
		model = config.DefaultModelForProvider(app.config.Provider)
	}

	// Try to resume the most recent session for continuity. A damaged store
	// must not prevent a fresh session, but it must not look like an empty
	// store either.
	resumed, resumeErr := sessionManager.ResumeLatestSessionWithError()
	if resumeErr == nil && resumed != nil {
		app.session = resumed
		rebuildRecord(resumed)
		// Historical chats retain their model without replacing the user's
		// default for new chats. An explicit environment pin wins in both.
		// An empty session has no conversation whose model to preserve, so
		// it follows the configured default too: otherwise a session created
		// before a boot-time model reset kept the stale model forever, and
		// the user's saved default never showed up until another chat began.
		app.applyResumeModel(resumed, model)
		// Apply configured persona if valid and session has no persona set
		if app.config.Persona != "" && resumed.Persona == "" {
			if p, err := persona.Parse(app.config.Persona); err == nil {
				resumed.Persona = p.String()
			}
		}
	} else {
		if resumeErr != nil {
			app.bootNotice = appendBootNotice(app.bootNotice,
				"Saved session could not be resumed; started a fresh session. Check session storage permissions or remove the damaged session file.")
		}
		app.session = sessionManager.CreateSession(model)
		// Apply configured persona to new session
		if app.config.Persona != "" {
			if p, err := persona.Parse(app.config.Persona); err == nil {
				app.session.Persona = p.String()
			}
		}
	}

	app.costTracker = usage.NewCostTracker()
	app.costTracker.SetModel(app.session.Model)
	app.initExecutionMode()
	app.syncAgentMode()

	return nil
}

func appendBootNotice(existing, notice string) string {
	if existing == "" {
		return notice
	}
	return existing + "\n" + notice
}

// initExecutionMode sets up the execution mode from config.
func (app *App) initExecutionMode() {
	app.executionMode = cli.EffectiveExecutionMode(app.config)
}
func (app *App) initCommands() {
	app.initCommandsCore()
	app.initCommandsGit()
	app.initCommandsSystem()
}

// validateConfig checks pre-flight configuration before calling LLM.
func (app *App) validateConfig() error {
	// Check API key for non-local providers
	if !config.IsLocalProvider(app.config.Provider) {
		if app.config.APIKey == "" {
			return fmt.Errorf("no API key configured. Run setup or set AGENT_HARNESS_API_KEY / OPENROUTER_API_KEY")
		}
	}
	// Check model is set
	if app.session.Model == "" {
		return fmt.Errorf("no model selected. Use /model <name> to select a model")
	}
	return nil
}

// tuiChatDelegate connects TUI chat to the app.

func (app *App) applyResumeModel(session *state.Session, fallback string) {
	if fallback != "" && (app.config.ModelPinned || session.Model == "" || len(session.Messages) == 0) {
		session.Model = fallback
	}
}
