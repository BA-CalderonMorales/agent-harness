package main

import (
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config/secure"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"time"
)

// wizardEndpoint returns the endpoint the wizard commits for a provider:
// an env-pinned AH_ENDPOINT_URL survives login, as does the saved endpoint
// when reconnecting to the same provider. A switch uses the provider default.
// The wizard's live model probe must test exactly
// this endpoint or its green check would lie about the app's state.
func (app *App) wizardEndpoint(provider string) string {
	if app.config.EndpointPinned || (app.config.Provider == provider && app.config.EndpointURL != "") {
		return app.config.EndpointURL
	}
	return config.DefaultEndpointForProvider(provider)
}

// wizardModels returns the model list the login wizard's model step
// shows for a candidate provider+key: a live ListModels() call against
// the endpoint the login will commit is the verified-connection proof,
// and the static catalog is the honest fallback when the probe fails
// (surfaced as an error, never a silent default). The probe is bounded:
// a dead endpoint must not hold the wizard hostage.
func (app *App) wizardModels(provider, apiKey string) ([]tui.ModelItem, error) {
	client := llm.NewHTTPClientWithBaseURL(provider, apiKey, app.wizardEndpoint(provider))
	client.HTTPClient.Timeout = 3 * time.Second

	ids, err := client.ListModels()
	if err != nil {
		if provider == "lemonade" {
			return nil, fmt.Errorf("local Lemonade at %s is unavailable: %w", app.wizardEndpoint(provider), err)
		}
		return getModelsForProvider(provider, getDefaultModel(provider)), err
	}
	if len(ids) == 0 {
		if provider == "lemonade" {
			return nil, fmt.Errorf("local Lemonade has no available models; pull a model, then refresh")
		}
		return getModelsForProvider(provider, getDefaultModel(provider)), nil
	}
	// The model the user last ran with this provider outranks the
	// catalog default, but only when the provider still serves it.
	lastUsed := app.storedModelForProvider(provider)
	if app.config.Provider == provider && app.config.Model != "" {
		lastUsed = app.config.Model
	}
	defaultID := getDefaultModel(provider)
	if lastUsed != "" {
		for _, id := range ids {
			if id == lastUsed {
				defaultID = lastUsed
				break
			}
		}
	}
	items := make([]tui.ModelItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, tui.ModelItem{
			ID:        id,
			Name:      id,
			Provider:  provider,
			IsDefault: id == defaultID,
		})
	}
	return items, nil
}

// completeLogin persists the modal login wizard's result: the provider,
// the (masked-input) API key, and the model. The key goes to the
// encrypted store; the provider/model go through the normal config
// commit path. The authenticated happy path greets with a fresh session
// and a pointer at /help. Runs on the event loop via SetLoginHandler.
func (app *App) completeLogin(provider, apiKey, model string, tuiApp *tui.App) {
	if provider == "" {
		return
	}
	// Save the outgoing session before switching the connection: a failed
	// save must abort the switch instead of pairing the new client with
	// the old session's model.
	if err := app.saveOutgoingSession(); err != nil {
		if tuiApp != nil {
			tuiApp.ShowStatus("Could not save the current session: "+err.Error(), "error")
		}
		return
	}
	endpoint := app.wizardEndpoint(provider)
	app.config.Provider = provider
	app.config.EndpointURL = endpoint
	if provider == "lemonade" || provider == "flm" || provider == "ollama" {
		app.config.Runtime = provider
	}
	app.config.ApplyTimeoutDefaults()
	authMsg := app.applyLoginCredentials(provider, apiKey, model)

	if model == "" {
		model = getDefaultModel(provider)
	}
	app.config.Model = model
	// startFreshSession saves the prior history with its original model.
	if app.costTracker != nil {
		app.costTracker.SetModel(model)
	}

	// Rebuild the client before the context lookup so discovery talks to
	// the provider being committed with the key just entered. The wizard
	// already fetched this endpoint's model list, so the lookup is a
	// cache hit in the common path. This is what keeps a 1M-window hosted
	// model from inheriting the local 8k default (and compacting at it).
	app.client = llm.NewHTTPClientWithBaseURLTimeout(app.config.Provider, app.config.APIKey, app.config.EndpointURL, app.config.HTTPTimeout)
	app.applyModelContext(model)
	app.loop = app.newConfiguredLoop()

	app.commitConfigChange()
	app.storeProviderModel(provider, model)

	notice := sprintf("Provider: %s · %s\n%s", provider, model, authMsg)
	if config.IsLocalProvider(provider) {
		notice = "First message loads the model if needed."
	}
	if err := app.createFreshSession(model); err != nil {
		notice += sprintf("\n[!] Could not start a fresh session: %v", err)
	}

	// Refresh the TUI state with the client and context already committed.
	tuiApp.SetChatModel(model)
	tuiApp.SetSettings(app.getSettings())
	tuiApp.SetRuntimeContext(app.config.Provider, app.config.Effort, app.cwd)
	tuiApp.SetModels(app.getModelItems())

	// Re-probe the new provider.
	prober := llm.NewHTTPProber(app.config.Provider, app.config.APIKey, app.config.EndpointURL)
	prober.Model = app.session.Model
	tuiApp.StartProviderProbe(prober)

	// Activate the fresh session the way OnNewChat does: the transcript
	// resets (the old conversation stays persisted app-side, never on
	// the pane), the notice opens the new session, and every tab hears
	// the new session ID.
	tuiApp.Send(tui.SessionActivatedMsg{
		SessionID:      app.session.ID,
		Transcript:     nil,
		Model:          app.session.Model,
		Persona:        app.session.Persona,
		Sessions:       app.getSessionInfos(),
		Notice:         notice,
		NoticeType:     "success",
		SwitchToChat:   true,
		PermissionMode: app.config.PermissionMode.String(),
		EstTokens:      app.session.EstimateTokens(),
	})

	// Land the user in chat, ready to type: the first-run happy path
	// never strands them on the home screen after authenticating. Runs
	// after SessionActivatedMsg so insert mode survives the view reset.
	tuiApp.Send(tui.LoginCompletedMsg{})
}

// startFreshSession rotates to a new empty session for the model — the
// app-side half of OnNewChat's new-chat path: the current session is
// saved first (its history stays resumable from the Sessions tab), the
// persona carries over as a durable setting, and the manager re-anchors
// on the fresh session.
func (app *App) startFreshSession(model string) error {
	if err := app.saveOutgoingSession(); err != nil {
		return err
	}
	return app.createFreshSession(model)
}

// saveOutgoingSession persists the current session while it still carries
// its own model. Callers that replace the connection must do this first so
// a failed save can abort before anything changes.
func (app *App) saveOutgoingSession() error {
	if app.session != nil && len(app.session.Messages) > 0 && app.sessionManager != nil {
		if _, err := app.sessionManager.SaveCurrent(); err != nil {
			return err
		}
	}
	return nil
}

// createFreshSession rotates to a new empty session after the outgoing one
// has already been saved, carrying persona and model fallback forward.
func (app *App) createFreshSession(model string) error {
	m := model
	personaName := ""
	if app.session != nil {
		if m == "" {
			m = app.session.Model
		}
		personaName = app.session.Persona
	}
	session := app.sessionManager.CreateSession(m)
	if session == nil {
		return fmt.Errorf("session manager returned no session")
	}
	session.Persona = personaName
	app.session = session
	app.sessionManager.SetCurrent(session)
	if _, err := app.sessionManager.SaveCurrent(); err != nil {
		return err
	}
	return nil
}

// applyLoginCredentials resolves the API key for the login result —
// typed key, local dummy, stored key, or an honest "none" — and
// persists it. One policy per early return, in priority order. The
// narration is returned, not sent: completeLogin composes it into the
// fresh session's greeting so the transcript reset never swallows it.
func (app *App) applyLoginCredentials(provider, apiKey, model string) string {
	if config.IsLocalProvider(provider) {
		app.config.APIKey = provider
		return sprintf("Local provider configured. Model: %s", model)
	}

	if apiKey != "" {
		app.config.APIKey = apiKey
		return app.saveTypedCredentials(provider, apiKey, model)
	}

	storedKey, ok := app.storedKeyForProvider(provider, secure.NewCredentialManager())
	if ok {
		// No key typed: use a key that can actually authenticate THIS
		// provider (env pin, encrypted store, or the config key when it
		// was already authenticating it). The message must not echo any
		// key material (not even the masked hint): chat messages
		// persist to session files and exports.
		app.config.APIKey = storedKey
		app.refreshStoredModel(provider, model)
		return sprintf("Using stored API key. Provider: %s", provider)
	}

	// No usable key for this provider: say so instead of sending a
	// stale or dummy credential as auth (a local dummy or another
	// provider's key 401s with "missing authentication header").
	app.config.APIKey = ""
	return sprintf("[!] No stored API key for %s. Run /login and paste the key, or set AH_API_KEY.", provider)
}

// getDefaultModel returns default model for provider.
func getDefaultModel(provider string) string {
	return config.DefaultModelForProvider(provider)
}

// getMemoryInfo formats system prompt and session memory context.
